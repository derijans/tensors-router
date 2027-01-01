package vllm

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
)

const legacyUnverifiedProfileID = "unverified-pypi"

type UnverifiedManifestSource struct {
	Settings        InstallSettings
	OperatingSystem string
	Architecture    string
}

func (source UnverifiedManifestSource) ManifestTrust() ManifestTrust {
	return ManifestTrustUnverified
}

func (source UnverifiedManifestSource) Load(context.Context) (Manifest, string, error) {
	settings := source.Settings.normalized()
	if err := settings.validate(); err != nil {
		return Manifest{}, "", err
	}
	operatingSystem := valueOrDefault(source.OperatingSystem, runtime.GOOS)
	architecture := valueOrDefault(source.Architecture, runtime.GOARCH)
	profiles := packageProfiles(settings, operatingSystem, architecture)
	if len(profiles) == 0 {
		return Manifest{}, "", fmt.Errorf("no vLLM packages are available for %s/%s", operatingSystem, architecture)
	}
	manifest := Manifest{SchemaVersion: 1, Release: valueOrDefault(settings.VLLMVersion, SupportedVLLMVersion), Profiles: profiles}
	digest, err := packageManifestDigest(manifest)
	return manifest, digest, err
}

func packageManifestDigest(manifest Manifest) (string, error) {
	packages := make([]*packageInstall, 0, len(manifest.Profiles))
	for _, profile := range manifest.Profiles {
		packages = append(packages, profile.packages)
	}
	content, err := json.Marshal(struct {
		Manifest Manifest
		Packages []*packageInstall
	}{manifest, packages})
	if err != nil {
		return "", fmt.Errorf("identify unverified vLLM packages: %w", err)
	}
	return sha256Hex(content), nil
}
