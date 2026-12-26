package update

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func (manager *Manager) downloadDirect(ctx context.Context, target downloadTarget, previous metadata) error {
	expectedHash, err := validateTarget(target)
	if err != nil {
		return err
	}
	request, err := newDirectRequest(ctx, target, previous)
	if err != nil {
		return err
	}
	response, err := manager.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusNotModified {
		previous.CheckedAt = manager.Now()
		previous.URL = target.URL
		previous.SHA256 = normalizedSHA256(target.SHA256)
		return manager.writeMetadata(target, previous)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("%s download failed with status %d", target.Name, response.StatusCode)
	}
	return manager.installDirect(ctx, target, response, expectedHash)
}

func newDirectRequest(ctx context.Context, target downloadTarget, previous metadata) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.URL, nil)
	if err != nil {
		return nil, err
	}
	installedIsUnchanged := previous.URL == target.URL && strings.EqualFold(previous.SHA256, target.SHA256) && fileMatchesSHA256(target.BinaryPath, target.SHA256)
	if installedIsUnchanged && previous.ETag != "" {
		request.Header.Set("If-None-Match", previous.ETag)
	}
	if installedIsUnchanged && previous.LastModified != "" {
		request.Header.Set("If-Modified-Since", previous.LastModified)
	}
	return request, nil
}

func (manager *Manager) installDirect(ctx context.Context, target downloadTarget, response *http.Response, expectedHash []byte) error {
	for _, directory := range []string{filepath.Dir(target.BinaryPath), target.DataDir} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return err
		}
	}
	payloadPath := target.BinaryPath + ".download"
	defer os.Remove(payloadPath)
	if err := saveVerifiedPayload(payloadPath, response.Body, expectedHash, target.Name); err != nil {
		return err
	}
	binarySHA256, promotion, err := installDownloadedPayload(ctx, payloadPath, target)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = promotion.Rollback()
		}
	}()
	if err := verifyPromotedBinary(target.BinaryPath, binarySHA256); err != nil {
		return err
	}
	next := metadata{
		CheckedAt:    manager.Now(),
		ETag:         response.Header.Get("ETag"),
		LastModified: response.Header.Get("Last-Modified"),
		URL:          target.URL,
		SHA256:       normalizedSHA256(target.SHA256),
		BinarySHA256: binarySHA256,
	}
	if err := manager.writeMetadata(target, next); err != nil {
		return err
	}
	committed = true
	return promotion.Commit()
}

func saveVerifiedPayload(payloadPath string, content io.Reader, expectedHash []byte, backendName string) error {
	output, err := os.OpenFile(payloadPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	downloadHash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(output, downloadHash), content)
	syncErr := syncStagedHandle(output)
	closeErr := output.Close()
	for _, err := range []error{copyErr, syncErr, closeErr} {
		if err != nil {
			return err
		}
	}
	if !hashMatches(downloadHash, expectedHash) {
		return fmt.Errorf("%s download sha256 mismatch", backendName)
	}
	return nil
}
