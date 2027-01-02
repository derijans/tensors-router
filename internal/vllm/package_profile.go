package vllm

import "fmt"

const installMethodPackages = "pypi"

type packageInstall struct {
	Device        string
	Requirement   string
	IndexURL      string
	ExtraIndexURL string
	TorchBackend  string
	BlockedReason string
	GGUFPlugin    string
	Footprint     packageFootprint
	deviceMissing bool
}

func packageProfiles(settings InstallSettings, operatingSystem string, architecture string) []Profile {
	if operatingSystem != "linux" || cpuWheelURLByArchitecture[architecture] == "" {
		return nil
	}
	profiles := []Profile{
		cudaPackageProfile(settings),
		cpuPackageProfile(settings, architecture),
	}
	if architecture == "amd64" {
		profiles = append(profiles, rocmPackageProfile(settings))
	}
	for index := range profiles {
		profile := &profiles[index]
		profile.InstallMethod = installMethodPackages
		profile.OperatingSystems = []string{operatingSystem}
		profile.Architectures = []string{architecture}
		profile.Devices = []string{profile.packages.Device}
		profile.packages.IndexURL = settings.IndexURL
		profile.packages.Footprint = packageFootprintByProfile[profile.ID]
	}
	return profiles
}

func cudaPackageProfile(settings InstallSettings) Profile {
	version := valueOrDefault(settings.VLLMVersion, SupportedVLLMVersion)
	return Profile{
		ID:            PackageProfileCUDA,
		Priority:      30,
		VLLMVersion:   version,
		PythonVersion: valueOrDefault(settings.PythonVersion, defaultPackagePython),
		packages: &packageInstall{
			Device:        "cuda",
			Requirement:   "vllm==" + version,
			ExtraIndexURL: settings.ExtraIndexURL,
			GGUFPlugin:    ggufPluginFor(version),
		},
	}
}

func rocmPackageProfile(settings InstallSettings) Profile {
	return Profile{
		ID:            PackageProfileROCm,
		Priority:      20,
		VLLMVersion:   rocmPackageVersion,
		PythonVersion: rocmPackagePython,
		packages: &packageInstall{
			Device:        "rocm",
			Requirement:   "vllm==" + rocmPackageVersion,
			ExtraIndexURL: rocmPackageIndexURL,
			BlockedReason: unsupportedVersionReason("ROCm", settings.VLLMVersion),
		},
	}
}

func cpuPackageProfile(settings InstallSettings, architecture string) Profile {
	return Profile{
		ID:            PackageProfileCPU,
		Priority:      10,
		VLLMVersion:   cpuPackageVersion,
		PythonVersion: valueOrDefault(settings.PythonVersion, defaultPackagePython),
		packages: &packageInstall{
			Device:        "cpu",
			Requirement:   "vllm @ " + cpuWheelURLByArchitecture[architecture],
			TorchBackend:  cpuTorchBackend,
			BlockedReason: unsupportedVersionReason("CPU", settings.VLLMVersion),
		},
	}
}

func unsupportedVersionReason(deviceName string, requestedVersion string) string {
	if requestedVersion == "" || requestedVersion == SupportedVLLMVersion {
		return ""
	}
	return fmt.Sprintf("this router installs vLLM %s for %s, not %s; clear the configured vLLM version", SupportedVLLMVersion, deviceName, requestedVersion)
}

func valueOrDefault(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func (profile Profile) installsPackages() bool {
	return profile.InstallMethod == installMethodPackages && profile.packages != nil
}

func (profile Profile) expectsDevice() bool {
	return profile.installsPackages() && profile.packages.Device != "cpu" && !profile.packages.deviceMissing
}

func (profile Profile) onHost(detection Detection) Profile {
	if !profile.installsPackages() {
		return profile
	}
	packages := *profile.packages
	packages.deviceMissing = !containsFold(detection.Devices, packages.Device)
	profile.packages = &packages
	return profile
}
