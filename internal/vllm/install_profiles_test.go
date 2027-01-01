package vllm

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func (harness *packageManagerHarness) offered(t *testing.T, settings InstallSettings) map[string]InstallProfile {
	t.Helper()
	profiles, err := harness.manager.InstallProfiles(context.Background(), settings)
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]InstallProfile, len(profiles))
	for _, profile := range profiles {
		byID[profile.ID] = profile
	}
	return byID
}

func TestEveryDeviceIsOfferedWhetherPresentOrNot(t *testing.T) {
	harness := newPackageManagerHarness(t, "cuda")
	offered := harness.offered(t, InstallSettings{AllowUnverified: true})
	for id, present := range map[string]bool{"cpu": true, "cuda": true, "rocm": false} {
		profile := offered[id]
		if profile.Device != id || profile.DevicePresent != present || profile.BlockedReason != "" || profile.Trust != string(ManifestTrustUnverified) {
			t.Errorf("%s is offered as %+v", id, profile)
		}
		if profile.Recommended != (id == "cuda") {
			t.Errorf("%s recommended = %v on a host with an NVIDIA GPU", id, profile.Recommended)
		}
		if profile.DownloadBytes == 0 || profile.InstalledBytes < profile.DownloadBytes {
			t.Errorf("%s has no usable size: %+v", id, profile)
		}
	}
}

func TestDevicesStayVisibleButBlockedWithoutTheOptIn(t *testing.T) {
	harness := newPackageManagerHarness(t)
	harness.detector.detection.Host.NUMALibraryMissing = true
	offered := harness.offered(t, InstallSettings{VLLMVersion: "0.34.0"})
	if len(offered) != 3 || offered["cuda"].BlockedReason != unverifiedInstallsAreOff || offered["cuda"].VLLMVersion != "0.34.0" {
		t.Fatalf("offered = %+v", offered)
	}
	if reason := harness.offered(t, InstallSettings{})["cpu"].BlockedReason; !strings.Contains(reason, "libnuma1") {
		t.Fatalf("the opt-in hides a reason that it cannot fix: %q", reason)
	}
}

func TestAFailedManifestCheckOffersNothing(t *testing.T) {
	harness := newPackageManagerHarness(t)
	for _, failure := range []string{"signature rejected", "metadata expired", "rollback detected", "connection refused", "digest mismatch"} {
		harness.source.err = errors.New(failure)
		profiles, err := harness.manager.InstallProfiles(context.Background(), InstallSettings{AllowUnverified: true})
		if err == nil || !strings.Contains(err.Error(), failure) || len(profiles) != 0 {
			t.Errorf("%s still offered %+v: %v", failure, profiles, err)
		}
	}
}

func TestASignedProfileNeedsItsDevice(t *testing.T) {
	options, _, detector, _, _, _ := testManagerOptions(t)
	harness := &packageManagerHarness{options: options, detector: detector}
	harness.start(t)
	if signed := harness.offered(t, InstallSettings{})["cuda"]; signed.BlockedReason != "" || !signed.DevicePresent || signed.Trust == string(ManifestTrustUnverified) {
		t.Fatalf("a signed profile with its device is offered as %+v", signed)
	}
	detector.detection.Devices = []string{"cpu"}
	if signed := harness.offered(t, InstallSettings{AllowUnverified: true})["cuda"]; signed.BlockedReason == "" || signed.DevicePresent {
		t.Fatalf("a signed profile without its device is offered as %+v", signed)
	}
}

func TestADeviceThatDoesNotFitIsBlockedWithItsReason(t *testing.T) {
	harness := newPackageManagerHarness(t)
	harness.manager.options.AvailableSpace = func(string) (int64, bool, error) { return 5_000_000_000, true, nil }
	offered := harness.offered(t, InstallSettings{AllowUnverified: true})
	if offered["cpu"].BlockedReason != "" || !strings.Contains(offered["rocm"].BlockedReason, "5.0 GB is free") {
		t.Fatalf("offered = %+v", offered)
	}
	if available := offered["rocm"].AvailableBytes; available == nil || *available != 5_000_000_000 {
		t.Fatalf("available bytes = %v", available)
	}
	harness.manager.options.AvailableSpace = func(string) (int64, bool, error) { return 0, false, nil }
	if unknown := harness.offered(t, InstallSettings{AllowUnverified: true})["rocm"]; unknown.AvailableBytes != nil || unknown.BlockedReason != "" {
		t.Fatalf("unknown free space is reported as %+v", unknown)
	}
}

func TestInterruptedInstallStopsOnceTheOptInIsWithdrawn(t *testing.T) {
	harness := newPackageManagerHarness(t)
	if err := harness.manager.Close(); err != nil {
		t.Fatal(err)
	}
	job := InitializationJob{JobID: "interrupted", BackendID: BackendID, State: JobRunning, SelectedProfile: "cuda", Phase: "installing_packages", Retryable: true, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := writeJSONAtomic(harness.manager.jobPath(), job, 0o600); err != nil {
		t.Fatal(err)
	}
	harness.options.InstallSettings = InstallSettings{}
	harness.start(t)
	harness.manager.workers.Wait()
	state := harness.manager.State(context.Background())
	if harness.installer.calls.Load() != 0 || state.LifecycleState != LifecycleFailed || !strings.Contains(state.Error, "allow_unverified_install") {
		t.Fatalf("an interrupted install went on without the opt-in: %#v", state)
	}
}

func TestAnOlderCompanionNeverInstallsWithOtherSettings(t *testing.T) {
	client := &Client{startSettings: InstallSettings{AllowUnverified: true, VLLMVersion: "0.34.0"}}
	same, err := client.withUnderstoodSettings(InitRequest{Profile: "cuda", Settings: &InstallSettings{AllowUnverified: true, VLLMVersion: " 0.34.0 "}})
	if err != nil || same.Settings != nil || same.Profile != "cuda" {
		t.Fatalf("an unchanged request became %+v: %v", same, err)
	}
	for _, changed := range []InstallSettings{{}, {VLLMVersion: "0.34.0"}, {AllowUnverified: true}} {
		if _, err := client.withUnderstoodSettings(InitRequest{Settings: &changed}); !errors.Is(err, ErrCompanionTooOld) {
			t.Errorf("%+v was sent to a companion that cannot read it: %v", changed, err)
		}
	}
	if _, err := client.InstallProfiles(context.Background(), InstallSettings{}); !errors.Is(err, ErrCompanionTooOld) {
		t.Fatalf("the missing method was called: %v", err)
	}
	client.capabilities = workerCapabilities()
	current, err := client.withUnderstoodSettings(InitRequest{Settings: &InstallSettings{}})
	if err != nil || current.Settings == nil {
		t.Fatalf("a current companion did not get the settings: %+v, %v", current, err)
	}
}
