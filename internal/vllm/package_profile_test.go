package vllm

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func linuxPackageManifest(t *testing.T, settings InstallSettings, architecture string) Manifest {
	t.Helper()
	manifest, _, err := UnverifiedManifestSource{Settings: settings, OperatingSystem: "linux", Architecture: architecture}.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

func linuxHost(devices ...string) Detection {
	return Detection{OS: "linux", Architecture: "amd64", Devices: append(devices, "cpu"), Prerequisites: map[string]bool{}, Host: HostFacts{Glibc: glibcVersion{Major: 2, Minor: 41}}}
}

func TestEachDeviceInstallsFromItsOwnPackages(t *testing.T) {
	manifest := linuxPackageManifest(t, InstallSettings{}, "amd64")
	for _, test := range []struct {
		profile   string
		version   string
		python    string
		required  []string
		forbidden []string
	}{
		{"cpu", "0.36.0+cpu", "3.12", []string{"vllm @ https://github.com/vllm-project/vllm/releases/download/v0.36.0/vllm-0.36.0%2Bcpu-cp311-abi3-manylinux_2_39_x86_64.whl", "--torch-backend cpu"}, []string{"--extra-index-url"}},
		{"cuda", "0.36.0", "3.12", []string{"vllm==0.36.0"}, []string{"--extra-index-url", "--torch-backend", "--index-url"}},
		{"rocm", "0.36.0+rocm101", "3.14", []string{"vllm==0.36.0+rocm101", "--extra-index-url https://wheels.vllm.ai/rocm/0.36.0/rocm101"}, []string{"--torch-backend"}},
	} {
		profile, err := SelectProfile(manifest, test.profile, linuxHost())
		if err != nil {
			t.Fatalf("%s: %v", test.profile, err)
		}
		if profile.VLLMVersion != test.version || profile.PythonVersion != test.python || !slices.Equal(profile.Devices, []string{test.profile}) {
			t.Errorf("%s resolved to version %q, Python %q, devices %v", test.profile, profile.VLLMVersion, profile.PythonVersion, profile.Devices)
		}
		arguments := strings.Join(packageInstallArguments(profile, "/environment"), " ")
		for _, fragment := range test.required {
			if !strings.Contains(arguments, fragment) {
				t.Errorf("%s: %q is missing in %s", test.profile, fragment, arguments)
			}
		}
		for _, fragment := range append(test.forbidden, "--offline", "--no-deps", "unsafe") {
			if strings.Contains(arguments, fragment) {
				t.Errorf("%s: unexpected %q in %s", test.profile, fragment, arguments)
			}
		}
	}
}

func TestConfiguredIndexesNeverReplaceTheSourceOfCPUAndROCmBuilds(t *testing.T) {
	manifest := linuxPackageManifest(t, InstallSettings{IndexURL: "https://mirror.example/simple", ExtraIndexURL: "https://torch.example/cu130"}, "amd64")
	for _, test := range []struct {
		profile    string
		extraIndex string
	}{
		{"cpu", ""},
		{"cuda", "https://torch.example/cu130"},
		{"rocm", rocmPackageIndexURL},
	} {
		profile, err := SelectProfile(manifest, test.profile, linuxHost())
		if err != nil {
			t.Fatal(err)
		}
		if profile.packages.IndexURL != "https://mirror.example/simple" || profile.packages.ExtraIndexURL != test.extraIndex {
			t.Errorf("%s uses index %q and extra index %q", test.profile, profile.packages.IndexURL, profile.packages.ExtraIndexURL)
		}
	}
}

func TestAnotherVersionIsInstalledForCUDAOnly(t *testing.T) {
	manifest := linuxPackageManifest(t, InstallSettings{VLLMVersion: "0.34.0"}, "amd64")
	cuda, err := SelectProfile(manifest, "cuda", linuxHost())
	if err != nil {
		t.Fatal(err)
	}
	if cuda.packages.Requirement != "vllm==0.34.0" || packageBlockedReason(cuda, linuxHost()) != "" {
		t.Fatalf("configured CUDA version was not honoured: %#v", cuda.packages)
	}
	for _, name := range []string{"cpu", "rocm"} {
		profile, err := SelectProfile(manifest, name, linuxHost())
		if err != nil {
			t.Fatal(err)
		}
		if reason := packageBlockedReason(profile, linuxHost()); !strings.Contains(reason, "0.34.0") || !strings.Contains(reason, SupportedVLLMVersion) {
			t.Errorf("%s with an unknown version was not refused clearly: %q", name, reason)
		}
	}
}

func TestARMOffersNoROCmPackages(t *testing.T) {
	manifest := linuxPackageManifest(t, InstallSettings{}, "arm64")
	host := Detection{OS: "linux", Architecture: "arm64", Devices: []string{"cpu"}}
	if _, err := SelectProfile(manifest, "rocm", host); err == nil {
		t.Fatal("ROCm packages were offered on arm64")
	}
	profile, err := SelectProfile(manifest, "auto", host)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(profile.packages.Requirement, "_aarch64.whl") {
		t.Fatalf("arm64 would install %q", profile.packages.Requirement)
	}
}

func TestPackageSelectionFollowsTheHostUnlessADeviceIsNamed(t *testing.T) {
	manifest := linuxPackageManifest(t, InstallSettings{}, "amd64")
	for _, test := range []struct {
		requested string
		devices   []string
		selected  string
		missing   bool
	}{
		{"auto", nil, "cpu", false},
		{"auto", []string{"cuda"}, "cuda", false},
		{"auto", []string{"rocm"}, "rocm", false},
		{"cuda", nil, "cuda", true},
		{"rocm", []string{"cuda"}, "rocm", true},
		{"cpu", []string{"cuda"}, "cpu", false},
		{legacyUnverifiedProfileID, nil, "cpu", false},
	} {
		host := linuxHost(test.devices...)
		profile, err := SelectProfile(manifest, test.requested, host)
		if err != nil {
			t.Fatalf("%s on %v: %v", test.requested, test.devices, err)
		}
		if profile.ID != test.selected || profile.onHost(host).packages.deviceMissing != test.missing {
			t.Errorf("%s on %v selected %s, device missing %v", test.requested, test.devices, profile.ID, profile.onHost(host).packages.deviceMissing)
		}
	}
}

func TestSignedProfilesStillNeedTheirDevice(t *testing.T) {
	if _, err := SelectProfile(testManifest(), "cuda", linuxHost()); err == nil || !strings.Contains(err.Error(), "detected device is unsupported") {
		t.Fatalf("a signed profile was selected without its device: %v", err)
	}
}

func TestManifestBytesCannotSelectPackageInstalls(t *testing.T) {
	manifest := linuxPackageManifest(t, InstallSettings{}, "amd64")
	if err := ValidateManifest(manifest); err == nil || !strings.Contains(err.Error(), "unsupported installation method") {
		t.Fatalf("a package profile passed manifest validation: %v", err)
	}
}

func TestPackageManifestIdentityCoversVersionAndIndexes(t *testing.T) {
	seen := map[string]InstallSettings{}
	for _, settings := range []InstallSettings{{}, {VLLMVersion: "0.34.0"}, {PythonVersion: "3.13"}, {IndexURL: "https://mirror.example/simple"}, {ExtraIndexURL: "https://torch.example/cu132"}} {
		source := UnverifiedManifestSource{Settings: settings, OperatingSystem: "linux", Architecture: "amd64"}
		_, digest, err := source.Load(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if previous, duplicate := seen[digest]; duplicate {
			t.Errorf("settings %+v and %+v share one identity", previous, settings)
		}
		seen[digest] = settings
	}
}

func TestInstallSettingsRejectValuesUVWouldMisread(t *testing.T) {
	for _, settings := range []InstallSettings{
		{VLLMVersion: "latest"},
		{VLLMVersion: "0.36.0 --index-url https://evil.example"},
		{VLLMVersion: "0.37.0rc1"},
		{PythonVersion: "/usr/bin/python3"},
		{IndexURL: "--no-index"},
		{IndexURL: "file:///tmp/packages"},
		{ExtraIndexURL: "torch.example/cu130"},
	} {
		if _, _, err := (UnverifiedManifestSource{Settings: settings, OperatingSystem: "linux", Architecture: "amd64"}).Load(context.Background()); err == nil {
			t.Errorf("settings %+v were accepted", settings)
		}
	}
}
