package vllm

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

type scriptedPython struct {
	torchOutput string
	importError error
	environment []string
	scripts     []string
}

func (python *scriptedPython) Run(_ context.Context, _ string, arguments []string, environment []string, _ string, output io.Writer) error {
	script := arguments[len(arguments)-1]
	python.scripts = append(python.scripts, script)
	python.environment = environment
	if strings.Contains(script, "import torch") {
		_, err := io.WriteString(output, python.torchOutput)
		return err
	}
	return python.importError
}

func TestTorchBuildMustMatchTheChosenDevice(t *testing.T) {
	const (
		cpuTorch  = `tensor-router-torch {"version":"2.14.0+cpu","cuda":null,"hip":null}`
		cudaTorch = `tensor-router-torch {"version":"2.14.0+cu130","cuda":"13.0","hip":null}`
		rocmTorch = `tensor-router-torch {"version":"2.14.0+rocm10.1.0","cuda":null,"hip":"10.1.0"}`
	)
	for _, test := range []struct {
		name    string
		device  string
		missing bool
		output  string
		failure string
	}{
		{"cpu build", "cpu", false, cpuTorch, ""},
		{"cuda build on a cpu install", "cpu", false, cudaTorch, "is a cuda build"},
		{"cuda without a gpu", "cuda", true, cudaTorch, ""},
		{"cuda with a gpu", "cuda", false, cudaTorch, ""},
		{"cpu build on a cuda install", "cuda", true, cpuTorch, "is a cpu build"},
		{"rocm without a gpu", "rocm", true, rocmTorch, ""},
		{"cuda build on a rocm install", "rocm", true, cudaTorch, "is a cuda build"},
		{"warnings around the report", "cuda", true, "UserWarning: no driver {x}\n" + cudaTorch + "\nbye", ""},
		{"rocm runtime messages", "rocm", true, "W0101 21:50:11.123456 4242 agent.cpp:358] agent topology: no platform matched\n" + rocmTorch + "\n", ""},
		{"no report", "cuda", true, "UserWarning: no driver", "reported nothing"},
	} {
		t.Run(test.name, func(t *testing.T) {
			profile := Profile{ID: test.device, InstallMethod: installMethodPackages, VLLMVersion: "0.36.0", PythonVersion: "3.12", packages: &packageInstall{Device: test.device, deviceMissing: test.missing}}
			python := &scriptedPython{torchOutput: test.output}
			err := CommandSmokeTester{Runner: python}.Test(context.Background(), profile, t.TempDir())
			if test.failure == "" && err != nil || test.failure != "" && (err == nil || !strings.Contains(err.Error(), test.failure)) {
				t.Fatalf("expected failure %q, got %v", test.failure, err)
			}
			if strings.Contains(strings.Join(python.scripts, "\n"), "is_available") {
				t.Fatal("the check of the packages depends on the GPU")
			}
		})
	}
}

func TestPackageImportFailureStopsTheInstall(t *testing.T) {
	profile := Profile{ID: "cpu", InstallMethod: installMethodPackages, VLLMVersion: "0.36.0+cpu", PythonVersion: "3.12", packages: &packageInstall{Device: "cpu"}}
	err := CommandSmokeTester{Runner: &scriptedPython{importError: errors.New("exit status 1")}}.Test(context.Background(), profile, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "import unverified vLLM install") {
		t.Fatalf("a failed import was accepted: %v", err)
	}
}

func TestInstalledVersionMayCarryALocalSuffixOnlyWhenNoneWasPinned(t *testing.T) {
	pythonPath, pythonVersion := requireRunnablePython(t)
	for _, test := range []struct {
		installed string
		expected  string
		accepted  bool
	}{
		{"0.36.0", "0.36.0", true},
		{"0.36.0+cu132", "0.36.0", true},
		{"0.36.0+cpu", "0.36.0+cpu", true},
		{"0.36.0", "0.36.0+rocm101", false},
		{"0.36.0+cpu", "0.36.0+rocm101", false},
		{"0.36.01", "0.36.0", false},
	} {
		packages := writeLocalVersionVLLMDistribution(t, test.installed, test.installed)
		output, err := runPythonCheck(pythonPath, packages, packageImportCheck(Profile{VLLMVersion: test.expected, PythonVersion: pythonVersion}))
		if (err == nil) != test.accepted {
			t.Errorf("installed %q for expected %q: accepted=%v: %s", test.installed, test.expected, err == nil, output)
		}
	}
}

func TestOnlyROCmPackageInstallsIgnoreTheSystemLibraryPath(t *testing.T) {
	environment := []string{"HOME=/environment", "LD_LIBRARY_PATH=/opt/rocm/lib"}
	for _, test := range []struct {
		method  string
		profile string
		kept    bool
	}{
		{installMethodPackages, PackageProfileROCm, false},
		{installMethodPackages, PackageProfileCUDA, true},
		{installMethodPackages, legacyUnverifiedProfileID, true},
		{"wheel", PackageProfileROCm, true},
	} {
		result := packageRuntimeEnvironment(test.method, test.profile, environment)
		if slices.Contains(result, "LD_LIBRARY_PATH=/opt/rocm/lib") != test.kept || !slices.Contains(result, "HOME=/environment") {
			t.Errorf("%s/%s got %v", test.method, test.profile, result)
		}
	}
}
