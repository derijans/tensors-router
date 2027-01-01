package vllm

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const (
	torchReportPrefix         = "tensor-router-torch "
	pythonVersionRequestCheck = "import sys,vllm,importlib.metadata; requested = %s; actual = '.'.join(map(str,sys.version_info[:3]))" +
		"; assert actual == requested or actual.startswith(requested + '.'), 'python ' + actual + ' does not match requested ' + requested"
	installedVersionCheck = "; expected = %s; installed = " + installedVLLMDistributionVersion +
		"; assert installed == expected or '+' not in expected and installed.startswith(expected + '+'), 'vllm ' + installed + ' does not match expected ' + expected"
	torchBuildReport     = "import torch,json; report = {'version': torch.__version__, 'cuda': torch.version.cuda, 'hip': getattr(torch.version, 'hip', None)}"
	torchReportStatement = "; print(" + `"` + torchReportPrefix + `"` + " + json.dumps(report))"
	torchBuildProbe      = torchBuildReport + torchReportStatement
	torchDeviceProbe     = torchBuildReport + "; report['available'] = torch.cuda.is_available()" + torchReportStatement
)

type torchReport struct {
	Version   string `json:"version"`
	CUDA      string `json:"cuda"`
	HIP       string `json:"hip"`
	Available bool   `json:"available"`
}

func (tester CommandSmokeTester) testPackages(ctx context.Context, profile Profile, environmentPath string) error {
	if profile.packages == nil {
		return fmt.Errorf("vLLM profile %q names no packages to check", profile.ID)
	}
	importCheck := []string{"-I", "-c", packageImportCheck(profile)}
	if err := tester.packageSteps(profile.ID, environmentPath).run(ctx, "import unverified vLLM install", environmentPythonPath(environmentPath), importCheck); err != nil {
		return err
	}
	report, err := tester.torchReport(ctx, profile.ID, environmentPath, torchBuildProbe)
	if err != nil {
		return err
	}
	return report.matchesDevice(profile.packages.Device)
}

func packageImportCheck(profile Profile) string {
	return fmt.Sprintf(pythonVersionRequestCheck+installedVersionCheck, strconv.Quote(profile.PythonVersion), strconv.Quote(profile.VLLMVersion))
}

func (tester CommandSmokeTester) packageSteps(profileID string, environmentPath string) installationSteps {
	environment := packageRuntimeEnvironment(installMethodPackages, profileID, isolatedRuntimeEnvironment(environmentPath, ""))
	return installationSteps{runner: tester.Runner, logs: tester.Logs, environment: environment, directory: environmentPath}
}

func (tester CommandSmokeTester) torchReport(ctx context.Context, profileID string, environmentPath string, probe string) (torchReport, error) {
	output, err := tester.packageSteps(profileID, environmentPath).output(ctx, "inspect installed torch build", environmentPythonPath(environmentPath), []string{"-I", "-c", probe})
	if err != nil {
		return torchReport{}, err
	}
	return parseTorchReport(output)
}

func parseTorchReport(output string) (torchReport, error) {
	for _, line := range strings.Split(output, "\n") {
		content, found := strings.CutPrefix(strings.TrimSpace(line), torchReportPrefix)
		if !found {
			continue
		}
		var report torchReport
		if err := json.Unmarshal([]byte(content), &report); err != nil {
			return torchReport{}, fmt.Errorf("inspect installed torch build: %w", err)
		}
		return report, nil
	}
	return torchReport{}, fmt.Errorf("inspect installed torch build: torch reported nothing")
}

func (report torchReport) matchesDevice(device string) error {
	if installed := report.device(); installed != device {
		return fmt.Errorf("a vLLM install for %s needs a matching torch build, but the resolved torch %q is a %s build", device, report.Version, installed)
	}
	return nil
}

func (report torchReport) device() string {
	switch {
	case report.HIP != "":
		return "rocm"
	case report.CUDA != "":
		return "cuda"
	default:
		return "cpu"
	}
}

func packageRuntimeEnvironment(installMethod string, profileID string, environment []string) []string {
	if installMethod != installMethodPackages || profileID != PackageProfileROCm {
		return environment
	}
	withoutSystemROCm := make([]string, 0, len(environment))
	for _, variable := range environment {
		if !strings.HasPrefix(variable, "LD_LIBRARY_PATH=") {
			withoutSystemROCm = append(withoutSystemROCm, variable)
		}
	}
	return withoutSystemROCm
}
