package backendmanagement

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"tensors-router/internal/backendarchive"
	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendrelease"
)

const MaximumPayloadBytes = 8 << 30

type announcedContent interface {
	AnnouncedBytes() int64
}

type versionedContent interface {
	FileVersion() (etag string, modifiedAt time.Time)
}

type Payload struct {
	FileName  string
	SizeBytes int64
	SHA256    string
	Open      func(ctx context.Context) (io.ReadCloser, error)
}

func (request InstallRequest) validatePayloads() error {
	for _, payload := range request.payloads() {
		if err := payload.validate(request.Provenance.Trust); err != nil {
			return err
		}
	}
	if len(request.Companions) == 0 {
		return nil
	}
	for _, payload := range request.payloads() {
		if backendarchive.DetectFormat(payload.FileName) == backendarchive.FormatNone {
			return invalidRequest("%s must be an archive, because this backend consists of several files", payload.FileName)
		}
	}
	return nil
}

func (payload Payload) validate(trust backendinventory.Trust) error {
	if payload.Open == nil {
		return invalidRequest("the backend file is missing")
	}
	if backendinventory.CleanFileName(payload.FileName) == "" {
		return invalidRequest("the backend file needs a name")
	}
	if payload.SizeBytes < 0 || payload.SizeBytes > MaximumPayloadBytes {
		return invalidRequest("the backend file must not be larger than %d GiB", MaximumPayloadBytes>>30)
	}
	if payload.SHA256 == "" && trust != backendinventory.TrustUploaded && trust != backendinventory.TrustUnchecked {
		return invalidRequest("a downloaded backend needs a SHA-256 to compare with")
	}
	if payload.SHA256 != "" && !backendrelease.ValidSHA256(strings.ToLower(payload.SHA256)) {
		return invalidRequest("the SHA-256 must have 64 hexadecimal characters")
	}
	return nil
}

func (manager *Manager) receiveAll(ctx context.Context, operation *Operation, staging *backendinventory.Staging, payloads []Payload) ([]backendinventory.Payload, error) {
	expected := expectedBytes(payloads)
	operation.expect(expected)
	if _, err := manager.measureSpace.Require(manager.directory.Path(), expected); err != nil {
		return nil, err
	}
	received := make([]backendinventory.Payload, len(payloads))
	for number, payload := range payloads {
		var err error
		if received[number], err = manager.receive(ctx, operation, staging, number, payload); err != nil {
			return nil, err
		}
	}
	return received, nil
}

func expectedBytes(payloads []Payload) int64 {
	total := int64(0)
	for _, payload := range payloads {
		total += payload.SizeBytes
	}
	return total
}

func (manager *Manager) receive(ctx context.Context, operation *Operation, staging *backendinventory.Staging, number int, payload Payload) (backendinventory.Payload, error) {
	writable, err := manager.measureSpace.Require(manager.directory.Path(), payload.SizeBytes)
	if err != nil {
		return backendinventory.Payload{}, err
	}
	limit := min(writable, MaximumPayloadBytes)
	if payload.SizeBytes > 0 {
		limit = payload.SizeBytes
	}
	content, err := payload.Open(ctx)
	if err != nil {
		return backendinventory.Payload{}, fmt.Errorf("open the backend file: %w", err)
	}
	defer content.Close()
	stopClosing := context.AfterFunc(ctx, func() { _ = content.Close() })
	defer stopClosing()

	if err := manager.requireSpaceForAnnounced(operation, payload, content); err != nil {
		return backendinventory.Payload{}, err
	}
	digest, size, err := store(staging, number, io.LimitReader(backendinventory.ContextReader(ctx, content), limit+1), operation)
	if ctx.Err() != nil {
		return backendinventory.Payload{}, context.Cause(ctx)
	}
	if err != nil {
		return backendinventory.Payload{}, fmt.Errorf("receive the backend file: %w", err)
	}
	received := backendinventory.Payload{Name: backendinventory.CleanFileName(payload.FileName), SHA256: digest, SizeBytes: size}
	if versioned, isVersioned := content.(versionedContent); isVersioned {
		received.ETag, received.ModifiedAt = versioned.FileVersion()
	}
	return received, payload.compare(received, limit)
}

func (manager *Manager) requireSpaceForAnnounced(operation *Operation, payload Payload, content io.Reader) error {
	announcing, announces := content.(announcedContent)
	if payload.SizeBytes > 0 || !announces || announcing.AnnouncedBytes() <= 0 {
		return nil
	}
	operation.expect(announcing.AnnouncedBytes())
	_, err := manager.measureSpace.Require(manager.directory.Path(), announcing.AnnouncedBytes())
	return err
}

func store(staging *backendinventory.Staging, number int, content io.Reader, progress io.Writer) (string, int64, error) {
	file, err := staging.CreatePayload(number)
	if err != nil {
		return "", 0, err
	}
	hash := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(file, hash, progress), content)
	if err := errors.Join(copyErr, file.Sync(), file.Close()); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

func (payload Payload) compare(received backendinventory.Payload, limit int64) error {
	if received.SizeBytes > limit {
		return unexpectedFile("the backend file is larger than the allowed %d bytes", limit)
	}
	if payload.SizeBytes > 0 && received.SizeBytes != payload.SizeBytes {
		return unexpectedFile("the backend file has %d bytes instead of the announced %d", received.SizeBytes, payload.SizeBytes)
	}
	if received.SizeBytes == 0 {
		return unexpectedFile("the backend file is empty")
	}
	if payload.SHA256 != "" && !strings.EqualFold(payload.SHA256, received.SHA256) {
		return unexpectedFile("the SHA-256 of the backend file is %s, expected %s", received.SHA256, strings.ToLower(payload.SHA256))
	}
	return nil
}
