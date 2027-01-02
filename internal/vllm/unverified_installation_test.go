//go:build vllm_embedded_uv && !windows

package vllm

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type linkingUVRunner struct {
	commands []recordedCommand
}

func (runner *linkingUVRunner) Run(_ context.Context, name string, arguments []string, environment []string, _ string, _ io.Writer) error {
	runner.commands = append(runner.commands, recordedCommand{name: name, arguments: arguments, environment: environment})
	if arguments[0] != "venv" {
		return nil
	}
	pythonRuntimes := environmentVariable(environment, "UV_PYTHON_INSTALL_DIR")
	if pythonRuntimes == "" {
		pythonRuntimes = filepath.Join(environmentVariable(environment, "HOME"), ".local", "share", "uv", "python")
	}
	return installPythonTheWayUVDoes(pythonRuntimes, arguments[len(arguments)-1])
}

func installPythonTheWayUVDoes(pythonRuntimes string, environmentPath string) error {
	patchRelease := filepath.Join(pythonRuntimes, "cpython-3.12.13")
	minorRelease := filepath.Join(pythonRuntimes, "cpython-3.12")
	if err := os.MkdirAll(patchRelease, 0o700); err != nil {
		return err
	}
	if err := os.Symlink(patchRelease, minorRelease); err != nil {
		return err
	}
	return linkStagedInterpreter(environmentPath, filepath.Join(minorRelease, "bin", "python3.12"))
}

func environmentVariable(environment []string, name string) string {
	for _, variable := range environment {
		if value, found := strings.CutPrefix(variable, name+"="); found {
			return value
		}
	}
	return ""
}

func TestDownloadedInterpreterSurvivesPromotionThroughTheManager(t *testing.T) {
	harness := newPackageManagerHarness(t)
	runner := &linkingUVRunner{}
	harness.manager.options.Installer = UVEnvironmentInstaller{Runner: runner, DataDir: harness.options.DataDir}
	if state := harness.install(t, InitRequest{Profile: "cuda"}); state.LifecycleState != LifecycleReady {
		t.Fatalf("install failed: %#v", state)
	}
	active := harness.activePath()
	if !interpreterExists(active) {
		t.Fatal("the promoted environment has no working interpreter")
	}
	for _, leftover := range []string{"uv-cache", "tmp"} {
		if _, err := os.Stat(filepath.Join(active, leftover)); !os.IsNotExist(err) {
			t.Errorf("%s was promoted with the environment", leftover)
		}
	}
	if staged, err := os.ReadDir(filepath.Join(harness.options.DataDir, "staging")); err != nil || len(staged) != 0 {
		t.Fatalf("staging was not cleared: %v %v", staged, err)
	}
	uvCommands := slices.DeleteFunc(runner.commands, func(command recordedCommand) bool { return filepath.Base(command.name) != "uv" })
	if len(uvCommands) != 3 {
		t.Fatalf("expected venv, vLLM and GGUF plugin install, got %#v", uvCommands)
	}
	for _, command := range uvCommands {
		if environmentVariable(command.environment, "UV_OFFLINE") != "" || environmentVariable(command.environment, "UV_NO_CONFIG") != "1" {
			t.Fatalf("unexpected uv environment %v", command.environment)
		}
		if !strings.HasPrefix(environmentVariable(command.environment, "TMPDIR"), filepath.Join(harness.options.DataDir, "staging")) {
			t.Fatal("uv would build in the small system temporary folder")
		}
	}
}
