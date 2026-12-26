package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"tensors-router/internal/backendrelease"
)

type downloadedPayload struct {
	path   string
	sha256 string
}

func (manager *Manager) downloadRelease(ctx context.Context, target downloadTarget) error {
	prepare := manager.prepareTrustedRelease
	if manager.prepareRepositoryRelease != nil {
		prepare = manager.prepareRepositoryRelease
	}
	release, trust, err := prepare(ctx, target, manager.hardware.Info(ctx))
	if err != nil {
		return err
	}
	if trust == nil || strings.TrimSpace(trust.CurrentDir) == "" || strings.TrimSpace(trust.StagingDir) == "" {
		return fmt.Errorf("%s trusted release did not prepare metadata for promotion", target.Name)
	}
	defer trust.Discard()
	payloads, cleanup, err := manager.downloadReleasePayloads(ctx, target, release.Payloads)
	if err != nil {
		return err
	}
	defer cleanup()
	return manager.installRelease(ctx, target, release, payloads, trust)
}

func (manager *Manager) installRelease(ctx context.Context, target downloadTarget, release backendrelease.ResolvedRelease, payloads []downloadedPayload, trust *backendrelease.StagedTrust) error {
	binaryHash, binaryPromotion, err := installReleasePayloads(ctx, payloadPaths(payloads), target)
	if err != nil {
		return err
	}
	var trustPromotion *installationPromotion
	committed := false
	defer func() {
		if !committed {
			_ = trustPromotion.Rollback()
			_ = binaryPromotion.Rollback()
		}
	}()
	if err := verifyPromotedBinary(target.BinaryPath, binaryHash); err != nil {
		return err
	}
	trustPromotion, err = promoteDirectory(trust.StagingDir, trust.CurrentDir)
	if err != nil {
		return err
	}
	if err := manager.writeMetadata(target, manager.releaseMetadata(release, payloads, binaryHash)); err != nil {
		return err
	}
	committed = true
	trustCleanupErr := trustPromotion.Commit()
	binaryCleanupErr := binaryPromotion.Commit()
	if trustCleanupErr != nil {
		return fmt.Errorf("remove previous trusted metadata: %w", trustCleanupErr)
	}
	if binaryCleanupErr != nil {
		return fmt.Errorf("remove previous executable: %w", binaryCleanupErr)
	}
	return nil
}

func (manager *Manager) releaseMetadata(release backendrelease.ResolvedRelease, payloads []downloadedPayload, binaryHash string) metadata {
	recorded := make([]payloadMetadata, len(payloads))
	for index, payload := range payloads {
		recorded[index] = payloadMetadata{URL: release.Payloads[index].URL, SHA256: payload.sha256}
	}
	primary := release.Payloads[0]
	return metadata{CheckedAt: manager.Now(), URL: primary.URL, SHA256: normalizedSHA256(primary.SHA256), BinarySHA256: binaryHash, ReleaseID: release.ID, ReleaseTag: release.Tag, Payloads: recorded}
}

func (manager *Manager) downloadReleasePayloads(ctx context.Context, target downloadTarget, assets []backendrelease.Asset) ([]downloadedPayload, func(), error) {
	if len(assets) == 0 {
		return nil, nil, fmt.Errorf("%s release has no payloads", target.Name)
	}
	if err := os.MkdirAll(target.DataDir, 0o755); err != nil {
		return nil, nil, err
	}
	temporaryDir, err := os.MkdirTemp(target.DataDir, target.Name+"-release-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(temporaryDir) }
	payloads := make([]downloadedPayload, len(assets))
	for index, asset := range assets {
		payloadPath := filepath.Join(temporaryDir, fmt.Sprintf("%d-%s", index, filepath.Base(urlPath(asset.URL))))
		digest, err := manager.downloadReleasePayload(ctx, target, asset, payloadPath)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		payloads[index] = downloadedPayload{path: payloadPath, sha256: digest}
	}
	return payloads, cleanup, nil
}

func (manager *Manager) downloadReleasePayload(ctx context.Context, target downloadTarget, asset backendrelease.Asset, payloadPath string) (string, error) {
	if err := validatePayloadURL(asset.URL, target.URLField); err != nil {
		return "", err
	}
	if !backendrelease.ValidSHA256(normalizedSHA256(asset.SHA256)) || asset.Size <= 0 {
		return "", fmt.Errorf("%s payload %s lacks trusted size or SHA-256", target.Name, asset.Name)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return "", err
	}
	response, err := manager.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return "", fmt.Errorf("%s download failed with status %d", target.Name, response.StatusCode)
	}
	if response.ContentLength >= 0 && response.ContentLength != asset.Size {
		return "", fmt.Errorf("%s download size mismatch", target.Name)
	}
	digest, written, err := writePayload(payloadPath, io.LimitReader(response.Body, asset.Size+1))
	if err != nil {
		return "", err
	}
	if written != asset.Size {
		return "", fmt.Errorf("%s download size mismatch", target.Name)
	}
	if digest != normalizedSHA256(asset.SHA256) {
		return "", fmt.Errorf("%s download sha256 mismatch", target.Name)
	}
	return digest, nil
}

func writePayload(payloadPath string, content io.Reader) (string, int64, error) {
	output, err := os.OpenFile(payloadPath, os.O_CREATE|os.O_RDWR|os.O_EXCL, 0o600)
	if err != nil {
		return "", 0, err
	}
	digest := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(output, digest), content)
	closeErr := output.Close()
	if copyErr != nil {
		return "", 0, copyErr
	}
	if closeErr != nil {
		return "", 0, closeErr
	}
	return hex.EncodeToString(digest.Sum(nil)), written, nil
}

func payloadPaths(payloads []downloadedPayload) []string {
	paths := make([]string, len(payloads))
	for index, payload := range payloads {
		paths[index] = payload.path
	}
	return paths
}

func urlPath(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "payload"
	}
	return parsed.Path
}
