package vllm

import (
	"context"
	"errors"
	"fmt"
)

type NoAuthorizedManifestSource struct{}

func (NoAuthorizedManifestSource) Load(context.Context) (Manifest, string, error) {
	return Manifest{}, "", fmt.Errorf("no TUF repository or pinned manifest is configured: %w", ErrManifestNotPublished)
}

func explainMissingManifest(err error, settings InstallSettings) error {
	if settings.AllowUnverified || !errors.Is(err, ErrManifestNotPublished) {
		return err
	}
	return fmt.Errorf("%w; installing vLLM without a signed or pinned manifest is turned off (vllm.allow_unverified_install)", err)
}

func unverifiedPackagesForThisHost(settings InstallSettings) ManifestSource {
	return UnverifiedManifestSource{Settings: settings}
}

func (manager *Manager) manifestSourceForInstall(settings InstallSettings) ManifestSource {
	authorized := manager.options.ManifestSource
	if !settings.AllowUnverified || staticManifestTrust(authorized) == ManifestTrustOperatorPinned {
		return authorized
	}
	return FallbackManifestSource{Primary: authorized, Fallback: manager.options.UnverifiedPackages(settings)}
}
