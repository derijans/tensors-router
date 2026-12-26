package update

import (
	"context"
	"net/http"
	"strings"
	"time"

	"tensors-router/internal/backendrelease"
	"tensors-router/internal/config"
	"tensors-router/internal/hardware"
)

type Manager struct {
	config                   config.Config
	client                   *http.Client
	hardware                 hardware.Source
	prepareRepositoryRelease func(context.Context, downloadTarget, hardware.Info) (backendrelease.ResolvedRelease, *backendrelease.StagedTrust, error)
	Now                      func() time.Time
}

func NewManager(config config.Config) *Manager {
	return &Manager{
		config: config,
		client: &http.Client{
			Timeout: 0,
		},
		hardware: hardware.NewCache(),
		Now:      time.Now,
	}
}

func (manager *Manager) Ensure(ctx context.Context) error {
	if !manager.config.Updates.Enabled {
		return nil
	}

	for _, target := range manager.targets() {
		previous := manager.readMetadata(target)
		if targetIsFresh(target, previous, manager.Now(), manager.config.Updates.CheckInterval) {
			continue
		}
		if err := manager.download(ctx, target, previous); err != nil {
			return err
		}
	}
	return nil
}

func (manager *Manager) Download(ctx context.Context) error {
	_, err := manager.DownloadedPaths(ctx)
	return err
}

func (manager *Manager) DownloadedPaths(ctx context.Context) ([]string, error) {
	paths := make([]string, 0)
	for _, target := range manager.targets() {
		if err := manager.download(ctx, target, manager.readMetadata(target)); err != nil {
			return nil, err
		}
		paths = append(paths, target.BinaryPath)
	}
	return paths, nil
}

func targetIsFresh(target downloadTarget, previous metadata, now time.Time, interval time.Duration) bool {
	if !fileExists(target.BinaryPath) || now.Sub(previous.CheckedAt) >= interval {
		return false
	}
	if target.URL == "" {
		return previous.ReleaseID != "" && previous.BinarySHA256 != "" && fileMatchesSHA256(target.BinaryPath, previous.BinarySHA256)
	}
	if previous.URL != target.URL || !strings.EqualFold(previous.SHA256, target.SHA256) {
		return false
	}
	if previous.BinarySHA256 != "" {
		return fileMatchesSHA256(target.BinaryPath, previous.BinarySHA256)
	}
	return fileMatchesSHA256(target.BinaryPath, target.SHA256)
}

func (manager *Manager) download(ctx context.Context, target downloadTarget, previous metadata) error {
	if strings.TrimSpace(target.URL) == "" {
		return manager.downloadRelease(ctx, target)
	}
	return manager.downloadDirect(ctx, target, previous)
}
