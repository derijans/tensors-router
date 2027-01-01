package vllm

import (
	"context"
	"fmt"
	"path/filepath"
)

const unverifiedInstallsAreOff = "installing without a signed or pinned manifest is turned off on this node"

type InstallProfile struct {
	ID             string `json:"id"`
	Device         string `json:"device"`
	DevicePresent  bool   `json:"device_present"`
	DeviceUnusable bool   `json:"device_unusable,omitempty"`
	Trust          string `json:"trust"`
	VLLMVersion    string `json:"vllm_version"`
	DownloadBytes  int64  `json:"download_bytes,omitempty"`
	InstalledBytes int64  `json:"installed_bytes,omitempty"`
	AvailableBytes *int64 `json:"available_bytes,omitempty"`
	Recommended    bool   `json:"recommended"`
	BlockedReason  string `json:"blocked_reason,omitempty"`
}

func (manager *Manager) InstallProfiles(ctx context.Context, settings InstallSettings) ([]InstallProfile, error) {
	ifAllowed := settings
	ifAllowed.AllowUnverified = true
	manifest, _, trust, err := manager.resolveManifest(ctx, ifAllowed)
	if err != nil {
		return nil, err
	}
	detection, err := manager.options.Detector.Detect(ctx)
	if err != nil {
		return nil, fmt.Errorf("detect vLLM prerequisites: %w", err)
	}
	available, err := manager.availableInstallSpace()
	if err != nil {
		return nil, err
	}
	installed := manager.checkDeviceOnRequest()
	recommended := manager.recommendedProfileID(manifest, detection)
	profiles := make([]InstallProfile, len(manifest.Profiles))
	for index, profile := range manifest.Profiles {
		if profiles[index], err = describeProfile(profile, detection); err != nil {
			return nil, err
		}
		profiles[index].Trust = string(trust)
		profiles[index].DeviceUnusable = profiles[index].DevicePresent && installed.DeviceUnusable && installed.Device == profiles[index].Device
		profiles[index].AvailableBytes = available
		profiles[index].Recommended = profile.ID == recommended
		if profiles[index].BlockedReason == "" {
			profiles[index].BlockedReason = manager.blockedBySettingsOrSpace(profile, trust, settings)
		}
	}
	return profiles, nil
}

func (manager *Manager) resolveManifest(ctx context.Context, settings InstallSettings) (Manifest, string, ManifestTrust, error) {
	manager.manifestMu.Lock()
	defer manager.manifestMu.Unlock()
	return ResolveManifest(ctx, manager.manifestSourceForInstall(settings))
}

func describeProfile(profile Profile, detection Detection) (InstallProfile, error) {
	described := InstallProfile{
		ID:            profile.ID,
		Device:        profileDevice(profile, detection),
		VLLMVersion:   profile.VLLMVersion,
		BlockedReason: requestedProfileRefusal(profile, detection),
	}
	described.DevicePresent = containsFold(detection.Devices, described.Device)
	if described.BlockedReason == "" {
		described.BlockedReason = packageBlockedReason(profile, detection)
	}
	if profile.installsPackages() {
		described.DownloadBytes = profile.packages.Footprint.DownloadBytes
		described.InstalledBytes = profile.packages.Footprint.InstalledBytes
		return described, nil
	}
	var err error
	described.DownloadBytes, err = profileArtifactBytes(profile)
	return described, err
}

func profileDevice(profile Profile, detection Detection) string {
	for _, device := range profile.Devices {
		if containsFold(detection.Devices, device) {
			return device
		}
	}
	if len(profile.Devices) == 0 {
		return ""
	}
	return profile.Devices[0]
}

func (manager *Manager) blockedBySettingsOrSpace(profile Profile, trust ManifestTrust, settings InstallSettings) string {
	if trust == ManifestTrustUnverified && !settings.AllowUnverified {
		return unverifiedInstallsAreOff
	}
	if err := manager.checkInstallSpace(profile); err != nil {
		return err.Error()
	}
	return ""
}

func (manager *Manager) recommendedProfileID(manifest Manifest, detection Detection) string {
	for _, requested := range []string{manager.options.DefaultProfile, "auto"} {
		if profile, err := SelectProfile(manifest, requested, detection); err == nil {
			return profile.ID
		}
	}
	return ""
}

func (manager *Manager) availableInstallSpace() (*int64, error) {
	if manager.options.AvailableSpace == nil {
		return nil, nil
	}
	available, known, err := manager.options.AvailableSpace(filepath.Join(manager.dataDir, "staging"))
	if err != nil {
		return nil, fmt.Errorf("check free space for vLLM: %w", err)
	}
	if !known {
		return nil, nil
	}
	return &available, nil
}
