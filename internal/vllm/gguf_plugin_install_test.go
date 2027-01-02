//go:build vllm_embedded_uv && !windows

package vllm

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

type pluginInstallRunner struct {
	registrationError error
	scripts           []string
}

func (runner *pluginInstallRunner) Run(_ context.Context, executable string, arguments []string, _ []string, _ string, _ io.Writer) error {
	runner.scripts = append(runner.scripts, strings.Join(arguments, " "))
	if arguments[0] == "-I" {
		return runner.registrationError
	}
	_, err := os.Stat(executable)
	return err
}

func TestGGUFPluginIsAddedToTheFinishedVLLMInstall(t *testing.T) {
	for _, registrationError := range []error{nil, errors.New("exit status 1")} {
		profile := Profile{ID: "cuda", PythonVersion: "3.12", InstallMethod: installMethodPackages, packages: &packageInstall{Device: "cuda", Requirement: "vllm==0.36.0", GGUFPlugin: ggufPluginVersion}}
		runner := &pluginInstallRunner{registrationError: registrationError}
		installer := UVEnvironmentInstaller{Runner: runner, DataDir: t.TempDir()}
		environmentPath := t.TempDir()
		if err := installer.Install(context.Background(), profile, nil, environmentPath, func(string) error { return nil }); err != nil {
			t.Fatal(err)
		}

		err := installer.InstallGGUFPlugin(context.Background(), profile, environmentPath)

		if !errors.Is(err, registrationError) || len(runner.scripts) != 4 || !strings.Contains(runner.scripts[2], "vllm-gguf-plugin==0.0.5") || !strings.Contains(runner.scripts[3], "register()") {
			t.Errorf("registration error %v: got %v after %q", registrationError, err, runner.scripts)
		}
	}
}
