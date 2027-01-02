package vllm

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestOnlyTheSupportedCUDAVersionBringsTheGGUFPlugin(t *testing.T) {
	for _, test := range []struct {
		profile string
		version string
		plugin  string
	}{
		{"cuda", "", "0.0.5"},
		{"cuda", "0.34.0", ""},
		{"cpu", "", ""},
		{"rocm", "", ""},
	} {
		profile, err := SelectProfile(linuxPackageManifest(t, InstallSettings{VLLMVersion: test.version}, "amd64"), test.profile, linuxHost())
		if err != nil {
			t.Fatal(err)
		}
		if profile.ggufPlugin() != test.plugin {
			t.Errorf("%s %s brings plugin %q, want %q", test.profile, test.version, profile.ggufPlugin(), test.plugin)
		}
		if slices.ContainsFunc(packageInstallArguments(profile, "/environment"), func(argument string) bool { return strings.Contains(argument, "gguf") }) {
			t.Errorf("%s: installing vLLM itself depends on the plugin", test.profile)
		}
	}
}

func TestGGUFPluginIsAddedWithoutChangingVLLM(t *testing.T) {
	profile, err := SelectProfile(linuxPackageManifest(t, InstallSettings{IndexURL: "https://mirror.example/simple"}, "amd64"), "cuda", linuxHost())
	if err != nil {
		t.Fatal(err)
	}
	arguments := strings.Join(ggufPluginInstallArguments(profile, "/environment"), " ")
	for _, fragment := range []string{"--only-binary vllm-gguf-plugin", "vllm==0.36.0 vllm-gguf-plugin==0.0.5", "--index-url https://mirror.example/simple"} {
		if !strings.Contains(arguments, fragment) {
			t.Errorf("%q is missing in %s", fragment, arguments)
		}
	}
}

func TestInstallReportsTheGGUFPlugin(t *testing.T) {
	harness := newPackageManagerHarness(t)
	if state := harness.install(t, InitRequest{Profile: "cuda"}); state.LifecycleState != LifecycleReady || state.GGUFPluginVersion != ggufPluginVersion {
		t.Fatalf("CUDA install reports %#v", state)
	}
	if err := harness.manager.Close(); err != nil {
		t.Fatal(err)
	}
	harness.start(t)
	if state := harness.manager.State(context.Background()); state.GGUFPluginVersion != ggufPluginVersion {
		t.Fatalf("the plugin is forgotten after a restart: %#v", state)
	}
	if state := harness.install(t, InitRequest{Profile: "cpu"}); state.LifecycleState != LifecycleReady || state.GGUFPluginVersion != "" || state.GGUFPluginError != "" {
		t.Fatalf("CPU install reports %#v", state)
	}
}

func TestFailedGGUFPluginKeepsVLLM(t *testing.T) {
	harness := newPackageManagerHarness(t)
	harness.installer.pluginError = errors.New("install the GGUF plugin: no matching distribution")
	state := harness.install(t, InitRequest{Profile: "cuda"})
	if state.LifecycleState != LifecycleReady || state.GGUFPluginVersion != "" || !strings.Contains(state.GGUFPluginError, "no matching distribution") || state.Error != "" {
		t.Fatalf("a failed plugin costs the vLLM install or is hidden: %#v", state)
	}
}
