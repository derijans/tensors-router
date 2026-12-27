package kobold

import (
	"slices"

	"tensors-router/internal/backendlaunch"
)

type LaunchProfile struct {
	InstallationID string
	BinaryPath     string
	WrapperPath    string
	ExtraArgs      []string
	HideWindow     bool
	Multiuser      int
	Quiet          bool
	SkipLauncher   bool
	NoModel        bool
}

type LaunchProfileSource interface {
	CurrentLaunchProfile() (LaunchProfile, error)
}

func (profile LaunchProfile) Installation() backendlaunch.Installation {
	return backendlaunch.Installation{ID: profile.InstallationID, BinaryPath: profile.BinaryPath}
}

func (profile LaunchProfile) Equal(other LaunchProfile) bool {
	return profile.Installation() == other.Installation() &&
		profile.WrapperPath == other.WrapperPath &&
		slices.Equal(profile.ExtraArgs, other.ExtraArgs) &&
		profile.HideWindow == other.HideWindow &&
		profile.Multiuser == other.Multiuser &&
		profile.Quiet == other.Quiet &&
		profile.SkipLauncher == other.SkipLauncher &&
		profile.NoModel == other.NoModel
}

type fixedLaunchProfile LaunchProfile

func (profile fixedLaunchProfile) CurrentLaunchProfile() (LaunchProfile, error) {
	return LaunchProfile(profile), nil
}

func (config ProcessConfig) launchProfileSource() LaunchProfileSource {
	if config.LaunchProfiles != nil {
		return config.LaunchProfiles
	}
	return fixedLaunchProfile{
		BinaryPath:   config.BinaryPath,
		ExtraArgs:    config.ExtraArgs,
		HideWindow:   config.HideWindow,
		Multiuser:    config.Multiuser,
		Quiet:        config.Quiet,
		SkipLauncher: config.SkipLauncher,
		NoModel:      config.NoModel,
	}
}

func (manager *Manager) currentLaunchProfile() (LaunchProfile, error) {
	profile, err := manager.launchProfiles.CurrentLaunchProfile()
	if err != nil {
		return LaunchProfile{}, err
	}
	if err := RejectForbiddenLaunchArgs(profile.ExtraArgs); err != nil {
		return LaunchProfile{}, err
	}
	profile.Multiuser = max(profile.Multiuser, 1)
	return profile, nil
}
