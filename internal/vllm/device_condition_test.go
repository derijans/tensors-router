package vllm

import (
	"context"
	"errors"
	"testing"
	"time"
)

func (harness *packageManagerHarness) settledState(t *testing.T) State {
	t.Helper()
	harness.manager.State(context.Background())
	harness.manager.workers.Wait()
	return harness.manager.State(context.Background())
}

func (harness *packageManagerHarness) restart(t *testing.T) {
	t.Helper()
	if err := harness.manager.Close(); err != nil {
		t.Fatal(err)
	}
	harness.start(t)
}

func TestAnUnusableGPUKeepsTheInstall(t *testing.T) {
	harness := newPackageManagerHarness(t, "rocm")
	harness.smoke.deviceUnusable.Store(true)
	state := harness.install(t, InitRequest{Profile: "rocm"})
	if state.LifecycleState != LifecycleReady || state.InstallProof != InstallProofImport || !state.InstallDeviceUnusable || state.InstallDeviceMissing {
		t.Fatalf("a complete install was discarded or reported as usable: %#v", state)
	}
	harness.restart(t)
	if state := harness.settledState(t); state.LifecycleState != LifecycleReady || !state.InstallDeviceUnusable {
		t.Fatalf("the state changed with a restart: %#v", state)
	}
}

func TestBrokenPackagesFailTheInstallWhateverTheGPUSays(t *testing.T) {
	harness := newPackageManagerHarness(t, "cuda")
	harness.smoke.err = errors.New("is a cpu build")
	if state := harness.install(t, InitRequest{Profile: "cuda"}); state.LifecycleState != LifecycleFailed || harness.smoke.deviceChecks.Load() != 0 {
		t.Fatalf("broken packages were kept: %#v", state)
	}
}

func TestASignedInstallIsNotKeptWithoutItsServingTest(t *testing.T) {
	options, _, _, _, _, smoke := testManagerOptions(t)
	harness := &packageManagerHarness{options: options, smoke: smoke}
	harness.start(t)
	smoke.err = errors.New("no usable accelerator")
	smoke.deviceUnusable.Store(true)
	if state := harness.install(t, InitRequest{Profile: "cuda"}); state.LifecycleState != LifecycleFailed {
		t.Fatalf("a signed install passed without serving: %#v", state)
	}
}

func TestTheStateFollowsAGPUThatComesAndGoes(t *testing.T) {
	harness := newPackageManagerHarness(t)
	if state := harness.install(t, InitRequest{Profile: "cuda"}); !state.InstallDeviceMissing {
		t.Fatalf("unexpected state %#v", state)
	}
	harness.detector.detection.Devices = []string{"cuda", "cpu"}
	harness.smoke.deviceUnusable.Store(true)
	if state := harness.settledState(t); state.InstallDeviceMissing || !state.InstallDeviceUnusable {
		t.Fatalf("an added GPU without a working driver is reported as %#v", state)
	}
	harness.detector.detection.Devices = []string{"cpu"}
	if state := harness.settledState(t); !state.InstallDeviceMissing || state.InstallDeviceUnusable {
		t.Fatalf("a removed GPU is reported as %#v", state)
	}
	harness.detector.detection.Devices = []string{"cuda", "cpu"}
	harness.smoke.deviceUnusable.Store(false)
	if state := harness.settledState(t); state.InstallDeviceMissing || state.InstallDeviceUnusable {
		t.Fatalf("a working GPU is reported as %#v", state)
	}
}

func TestPollingNeverStartsTorchAgain(t *testing.T) {
	harness := newPackageManagerHarness(t, "cuda")
	harness.smoke.deviceUnusable.Store(true)
	harness.install(t, InitRequest{Profile: "cuda"})
	checksOfTheInstall := harness.smoke.deviceChecks.Load()
	for range 50 {
		harness.settledState(t)
	}
	if checks := harness.smoke.deviceChecks.Load(); checks != checksOfTheInstall {
		t.Fatalf("polling asked torch %d times", checks-checksOfTheInstall)
	}
}

func TestARepairedGPUIsNoticedAtARestartAndWhenTheDialogIsOpened(t *testing.T) {
	harness := newPackageManagerHarness(t, "cuda")
	harness.smoke.deviceUnusable.Store(true)
	harness.install(t, InitRequest{Profile: "cuda"})
	checksOfTheInstall := harness.smoke.deviceChecks.Load()

	if offered := harness.offered(t, InstallSettings{AllowUnverified: true}); !offered["cuda"].DeviceUnusable || offered["cpu"].DeviceUnusable {
		t.Fatalf("offered = %+v", offered)
	}
	if checks := harness.smoke.deviceChecks.Load(); checks != checksOfTheInstall {
		t.Fatal("torch was asked again within the minimum wait")
	}
	harness.smoke.deviceUnusable.Store(false)
	later := time.Now().Add(deviceCheckMinimumWait)
	harness.manager.now = func() time.Time { return later }
	harness.offered(t, InstallSettings{AllowUnverified: true})
	if state := harness.settledState(t); state.InstallDeviceUnusable {
		t.Fatalf("opening the dialog did not notice the repaired GPU: %#v", state)
	}
	harness.smoke.deviceUnusable.Store(true)
	harness.restart(t)
	if state := harness.settledState(t); !state.InstallDeviceUnusable {
		t.Fatalf("a restart did not notice the broken driver: %#v", state)
	}
}

func TestOnlyAPositiveAnswerOfTorchCountsAsUsable(t *testing.T) {
	const report = `tensor-router-torch {"version":"2.14.0+cu130","cuda":"13.0","hip":null`
	for name, test := range map[string]struct {
		python *scriptedPython
		usable bool
	}{
		"usable":    {&scriptedPython{torchOutput: report + `,"available":true}`}, true},
		"unusable":  {&scriptedPython{torchOutput: report + `,"available":false}`}, false},
		"no answer": {&scriptedPython{torchOutput: "Segmentation fault"}, false},
	} {
		if got := (CommandSmokeTester{Runner: test.python}).DeviceUsable(context.Background(), "cuda", t.TempDir()); got != test.usable {
			t.Errorf("%s: usable = %v", name, got)
		}
	}
}
