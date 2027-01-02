package vllm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

type packageManagerHarness struct {
	manager   *Manager
	detector  *staticDetector
	installer *controlledInstaller
	smoke     *controlledSmokeTester
	source    *staticManifestSource
	options   ManagerOptions
}

func newPackageManagerHarness(t *testing.T, devices ...string) *packageManagerHarness {
	t.Helper()
	options, source, detector, _, installer, smoke := testManagerOptions(t)
	source.err = fmt.Errorf("no runtime manifest: %w", ErrManifestNotPublished)
	detector.detection = linuxHost(devices...)
	options.UnverifiedPackages = func(settings InstallSettings) ManifestSource {
		return UnverifiedManifestSource{Settings: settings, OperatingSystem: "linux", Architecture: "amd64"}
	}
	options.InstallSettings = InstallSettings{AllowUnverified: true}
	harness := &packageManagerHarness{detector: detector, installer: installer, smoke: smoke, source: source, options: options}
	harness.start(t)
	return harness
}

func (harness *packageManagerHarness) start(t *testing.T) {
	t.Helper()
	manager, err := NewManager(harness.options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Close() })
	harness.manager = manager
}

func (harness *packageManagerHarness) install(t *testing.T, request InitRequest) State {
	t.Helper()
	job, err := harness.manager.StartInitialization(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		harness.manager.mu.Lock()
		finished := harness.manager.job.JobID == job.JobID && !harness.manager.job.inProgress()
		harness.manager.mu.Unlock()
		if finished {
			harness.manager.workers.Wait()
			return harness.manager.State(context.Background())
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("install did not finish")
	return State{}
}

func (harness *packageManagerHarness) activePath() string {
	harness.manager.mu.Lock()
	defer harness.manager.mu.Unlock()
	return harness.manager.active.Path
}

func (harness *packageManagerHarness) environments(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(harness.manager.environmentsDirectory())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestInstallWithoutTheDeviceIsReadyButNotProvenToServe(t *testing.T) {
	harness := newPackageManagerHarness(t)
	state := harness.install(t, InitRequest{Profile: "cuda"})
	if state.LifecycleState != LifecycleReady || state.InstallDevice != "cuda" || !state.InstallDeviceMissing || state.InstallProof != InstallProofImport || state.ManifestTrust != string(ManifestTrustUnverified) {
		t.Fatalf("the install hides what was not proven: %#v", state)
	}
}

func TestSignedInstallReportsServingProof(t *testing.T) {
	options, _, _, _, _, _ := testManagerOptions(t)
	harness := &packageManagerHarness{options: options}
	harness.start(t)
	if state := harness.install(t, InitRequest{Profile: "cuda"}); state.LifecycleState != LifecycleReady || state.InstallProof != InstallProofServing {
		t.Fatalf("unexpected state %#v", state)
	}
}

func TestInstallSettingsOfTheRequestDecideWhetherUnverifiedPackagesAreAllowed(t *testing.T) {
	harness := newPackageManagerHarness(t)
	refused := harness.install(t, InitRequest{Settings: &InstallSettings{}})
	if refused.LifecycleState != LifecycleFailed || !strings.Contains(refused.Error, "allow_unverified_install") || harness.installer.calls.Load() != 0 {
		t.Fatalf("a request without the opt-in was not refused: %#v", refused)
	}
	harness.manager.options.InstallSettings = InstallSettings{}
	allowed := harness.install(t, InitRequest{Profile: "cuda", Settings: &InstallSettings{AllowUnverified: true, VLLMVersion: "0.34.0"}})
	if allowed.LifecycleState != LifecycleReady || allowed.RuntimeVersion != "0.34.0" {
		t.Fatalf("settings of the request were not used: %#v", allowed)
	}
}

func TestOnlyAMissingManifestOpensTheUnverifiedTier(t *testing.T) {
	harness := newPackageManagerHarness(t)
	for _, failure := range []string{"signature rejected", "metadata expired", "rollback detected", "connection refused", "digest mismatch"} {
		harness.source.err = errors.New(failure)
		state := harness.install(t, InitRequest{})
		if state.LifecycleState != LifecycleFailed || !strings.Contains(state.Error, failure) || harness.installer.calls.Load() != 0 {
			t.Errorf("%s did not fail closed: %#v", failure, state)
		}
	}
}

func TestPinnedManifestNeverFallsBackToUnverifiedPackages(t *testing.T) {
	harness := newPackageManagerHarness(t)
	harness.manager.options.ManifestSource = stubManifestSource{err: ErrManifestNotPublished, trust: ManifestTrustOperatorPinned}
	if state := harness.install(t, InitRequest{}); state.LifecycleState != LifecycleFailed || harness.installer.calls.Load() != 0 {
		t.Fatalf("an operator-pinned manifest was replaced by unverified packages: %#v", state)
	}
}

func TestDamagedFallbackManifestIsNotReportedAsMissing(t *testing.T) {
	source := FallbackManifestSource{
		Primary:  stubManifestSource{err: ErrManifestNotPublished},
		Fallback: stubManifestSource{err: errors.New("decode vLLM manifest: unexpected EOF")},
	}
	if _, _, _, err := source.Resolve(context.Background()); err == nil || errors.Is(err, ErrManifestNotPublished) {
		t.Fatalf("a damaged embedded manifest would open the next tier: %v", err)
	}
}

func TestFailedReinstallKeepsTheWorkingEnvironment(t *testing.T) {
	harness := newPackageManagerHarness(t)
	harness.install(t, InitRequest{Profile: "cpu"})
	working := harness.activePath()
	harness.smoke.err = errors.New("import failed")
	state := harness.install(t, InitRequest{Profile: "cuda"})
	if state.LifecycleState != LifecycleReady || state.InstallDevice != "cpu" || state.SelectedProfile != "cpu" || state.Error != "" || !strings.Contains(state.LastInstallError, "import failed") {
		t.Fatalf("a failed reinstall hides the working environment: %#v", state)
	}
	if harness.activePath() != working || !interpreterExists(working) {
		t.Fatal("a failed reinstall touched the working environment")
	}
	harness.smoke.err = nil
	if state := harness.install(t, InitRequest{Profile: "cuda"}); state.LastInstallError != "" || state.InstallDevice != "cuda" {
		t.Fatalf("a later success keeps the old failure: %#v", state)
	}
}

func TestReinstallReplacesAnEnvironmentWithoutInterpreter(t *testing.T) {
	harness := newPackageManagerHarness(t)
	harness.install(t, InitRequest{Profile: "cpu"})
	broken := harness.activePath()
	if err := os.Remove(environmentPythonPath(broken)); err != nil {
		t.Fatal(err)
	}
	if err := harness.manager.Close(); err != nil {
		t.Fatal(err)
	}
	harness.start(t)
	if state := harness.manager.State(context.Background()); state.LifecycleState != LifecycleNeedsInit {
		t.Fatalf("an environment that cannot start is still reported as usable: %#v", state)
	}
	if state := harness.install(t, InitRequest{Profile: "cpu"}); state.LifecycleState != LifecycleReady {
		t.Fatalf("reinstall failed: %#v", state)
	}
	if repaired := harness.activePath(); repaired == broken || !interpreterExists(repaired) {
		t.Fatal("the same install inputs reused the broken environment")
	}
	if remaining := harness.environments(t); len(remaining) != 1 {
		t.Fatalf("the broken environment was left behind: %v", remaining)
	}
}

func TestPreviousEnvironmentIsRemovedOnlyWhenNoRuntimeUsesIt(t *testing.T) {
	harness := newPackageManagerHarness(t)
	harness.install(t, InitRequest{Profile: "cpu"})
	previous := harness.activePath()
	release := harness.manager.leaseEnvironment(previous)
	harness.install(t, InitRequest{Profile: "cuda"})
	if !interpreterExists(previous) {
		t.Fatal("an environment was removed while a runtime used it")
	}
	release()
	harness.manager.removeUnusedEnvironments()
	if _, err := os.Stat(previous); !os.IsNotExist(err) {
		t.Fatalf("the unused environment still takes space: %v", err)
	}
	if !interpreterExists(harness.activePath()) {
		t.Fatal("cleanup removed the active environment")
	}
}

type exitingRuntimeChild struct{ exit chan struct{} }

func (child *exitingRuntimeChild) Wait() error                { <-child.exit; return nil }
func (child *exitingRuntimeChild) Stop(context.Context) error { return nil }

func TestRuntimeExitFreesItsReplacedEnvironment(t *testing.T) {
	harness := newPackageManagerHarness(t)
	harness.install(t, InitRequest{Profile: "cpu"})
	previous := harness.activePath()
	child := &exitingRuntimeChild{exit: make(chan struct{})}
	process := &runtimeProcess{child: child, logs: newBoundedLog(16), releaseEnvironment: harness.manager.leaseEnvironment(previous)}
	harness.install(t, InitRequest{Profile: "cuda"})
	if !interpreterExists(previous) {
		t.Fatal("the environment of a running process was removed")
	}
	close(child.exit)
	harness.manager.watchRuntime(RuntimeGeneration, process)
	harness.manager.workers.Wait()
	if _, err := os.Stat(previous); !os.IsNotExist(err) {
		t.Fatalf("the replaced environment outlived its last process: %v", err)
	}
}

func TestInterruptedReinstallIsNotReportedAsComplete(t *testing.T) {
	harness := newPackageManagerHarness(t)
	harness.install(t, InitRequest{Profile: "cpu"})
	if err := harness.manager.Close(); err != nil {
		t.Fatal(err)
	}
	job := harness.manager.job
	job.JobID, job.State = "interrupted-reinstall", JobRunning
	if err := writeJSONAtomic(harness.manager.jobPath(), job, 0o600); err != nil {
		t.Fatal(err)
	}
	installsBefore := harness.installer.calls.Load()
	harness.start(t)
	harness.manager.workers.Wait()
	if harness.installer.calls.Load() != installsBefore+1 {
		t.Fatal("the interrupted reinstall was marked complete without running")
	}
}

func TestUnmetPreconditionsStopBeforeAnythingIsInstalled(t *testing.T) {
	for _, test := range []struct {
		name    string
		profile string
		prepare func(*packageManagerHarness)
		message string
	}{
		{"old glibc", "cpu", func(h *packageManagerHarness) { h.detector.detection.Host.Glibc = glibcVersion{Major: 2, Minor: 36} }, "glibc 2.39"},
		{"no libnuma", "cpu", func(h *packageManagerHarness) { h.detector.detection.Host.NUMALibraryMissing = true }, "libnuma1"},
		{"old processor", "cpu", func(h *packageManagerHarness) { h.detector.detection.Host.VectorInstructionsMissing = true }, "AVX2"},
		{"no C++ compiler", "cpu", func(h *packageManagerHarness) { h.detector.detection.Host.CXXCompilerMissing = true }, "install the package g++"},
		{"full disk", "rocm", func(h *packageManagerHarness) {
			h.manager.options.AvailableSpace = func(string) (int64, bool, error) { return 10_000_000_000, true, nil }
		}, "10.0 GB is free"},
	} {
		t.Run(test.name, func(t *testing.T) {
			harness := newPackageManagerHarness(t)
			test.prepare(harness)
			state := harness.install(t, InitRequest{Profile: test.profile})
			if state.LifecycleState != LifecycleFailed || !strings.Contains(state.Error, test.message) || harness.installer.calls.Load() != 0 {
				t.Fatalf("expected refusal naming %q, got %#v", test.message, state)
			}
		})
	}
}

func TestCPURequirementsDoNotBlockCUDA(t *testing.T) {
	harness := newPackageManagerHarness(t)
	harness.detector.detection.Host = HostFacts{Glibc: glibcVersion{Major: 2, Minor: 36}, NUMALibraryMissing: true, VectorInstructionsMissing: true, CXXCompilerMissing: true}
	if state := harness.install(t, InitRequest{Profile: "cuda"}); state.LifecycleState != LifecycleReady {
		t.Fatalf("CUDA was refused for a CPU requirement: %#v", state)
	}
}
