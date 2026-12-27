package main

import (
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendlaunch"
	"tensors-router/internal/config"
	"tensors-router/internal/kobold"
	"tensors-router/internal/native"
	"tensors-router/internal/proxy"
)

type launchProfiles struct {
	startSettings func() config.Config
	installations map[string]*backendlaunch.Selection
}

func (profiles launchProfiles) installationSources() map[string]proxy.BackendInstallationSource {
	sources := make(map[string]proxy.BackendInstallationSource, len(profiles.installations))
	for backendID, selection := range profiles.installations {
		sources[backendID] = selection
	}
	return sources
}

func (profiles launchProfiles) kobold() kobold.LaunchProfileSource {
	return koboldLaunchProfiles{installation: profiles.installations[backendkind.KoboldCPP], startSettings: profiles.startSettings}
}

func (profiles launchProfiles) native(backendID string, section func(config.Config) config.NativeServerConfig) native.LaunchProfileSource {
	return nativeLaunchProfiles{
		installation:  profiles.installations[backendID],
		startSettings: func() config.NativeServerConfig { return section(profiles.startSettings()) },
	}
}

type koboldLaunchProfiles struct {
	installation  *backendlaunch.Selection
	startSettings func() config.Config
}

func (profiles koboldLaunchProfiles) CurrentLaunchProfile() (kobold.LaunchProfile, error) {
	installation, err := profiles.installation.Current()
	if err != nil {
		return kobold.LaunchProfile{}, err
	}
	settings := profiles.startSettings().Kobold
	return kobold.LaunchProfile{
		InstallationID: installation.ID,
		BinaryPath:     installation.BinaryPath,
		WrapperPath:    settings.WrapperPath,
		ExtraArgs:      settings.ExtraArgs,
		HideWindow:     settings.HideWindow,
		Multiuser:      settings.Multiuser,
		Quiet:          settings.Quiet,
		SkipLauncher:   settings.SkipLauncher,
		NoModel:        settings.NoModel,
	}, nil
}

type nativeLaunchProfiles struct {
	installation  *backendlaunch.Selection
	startSettings func() config.NativeServerConfig
}

func (profiles nativeLaunchProfiles) CurrentLaunchProfile() (native.LaunchProfile, error) {
	installation, err := profiles.installation.Current()
	if err != nil {
		return native.LaunchProfile{}, err
	}
	settings := profiles.startSettings()
	return native.LaunchProfile{
		InstallationID: installation.ID,
		BinaryPath:     installation.BinaryPath,
		WrapperPath:    settings.WrapperPath,
		ExtraArgs:      settings.ExtraArgs,
		HideWindow:     settings.HideWindow,
	}, nil
}
