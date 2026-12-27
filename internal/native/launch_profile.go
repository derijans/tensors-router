package native

import (
	"slices"

	"tensors-router/internal/backendendpoint"
	"tensors-router/internal/backendlaunch"
)

type LaunchProfile struct {
	InstallationID string
	BinaryPath     string
	WrapperPath    string
	ExtraArgs      []string
	HideWindow     bool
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
		profile.HideWindow == other.HideWindow
}

type fixedLaunchProfile LaunchProfile

func (profile fixedLaunchProfile) CurrentLaunchProfile() (LaunchProfile, error) {
	return LaunchProfile(profile), nil
}

func (config ProcessConfig) launchProfileSource() LaunchProfileSource {
	if config.LaunchProfiles != nil {
		return config.LaunchProfiles
	}
	return fixedLaunchProfile{BinaryPath: config.BinaryPath, ExtraArgs: config.ExtraArgs, HideWindow: config.HideWindow}
}

func (manager *Manager) currentLaunchProfile() (LaunchProfile, error) {
	profile, err := manager.launchProfiles.CurrentLaunchProfile()
	if err != nil {
		return LaunchProfile{}, err
	}
	if err := manager.rejectExtraArgs(profile.ExtraArgs); err != nil {
		return LaunchProfile{}, err
	}
	return profile, nil
}

func rejectBindingArgs(args []string) error {
	return backendendpoint.RejectConflictingArgs(args, "--host", "--port", "--listen-ip", "--listen-port")
}

func rejectSDCPPExtraArgs(args []string) error {
	if err := RejectSDCPPReservedArgs(args); err != nil {
		return err
	}
	return rejectBindingArgs(args)
}

func rejectWhisperExtraArgs(args []string) error {
	if err := backendendpoint.RejectConflictingArgs(args, "--public", "--public-path", "--request-path", "--inference-path", "--convert", "--no-convert", "--tmp-dir"); err != nil {
		return err
	}
	return rejectBindingArgs(args)
}
