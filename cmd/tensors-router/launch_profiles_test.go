package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendlaunch"
	"tensors-router/internal/backendsettings"
	"tensors-router/internal/kobold"
	"tensors-router/internal/native"
	"tensors-router/internal/proxy"
)

func TestChangedStartSettingsReachTheNextStartWhileAddressesStay(t *testing.T) {
	site := newServeSite(t, "")
	site.enableManagement(t, site.portableDefaults(), backendsettings.Values{
		"kobold.backend_url": "http://127.0.0.1:47001", "llama.backend_url": "http://127.0.0.1:47002",
	})
	runtime := site.openRuntime(t)
	if err := os.WriteFile(filepath.Join(site.directory, "kcpps", "text.kcpps"), []byte(`{"model_param":"text.gguf"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime.prepareBackendManagement(t.Context())
	if err := runtime.createBackendFamilies(); err != nil {
		t.Fatal(err)
	}
	for _, selection := range runtime.launchProfiles.installations {
		selection.Select(backendlaunch.Installation{ID: "0011aabb", BinaryPath: "installed"})
	}

	if _, err := runtime.backendSettings.Change(context.Background(), backendsettings.Values{
		"kobold.backend_url": "http://127.0.0.1:47101", "kobold.multiuser": "7", "kobold.extra_args": `["--changed"]`,
		"llama.backend_url": "http://127.0.0.1:47102", "llama.extra_args": `["--changed"]`,
	}); err != nil {
		t.Fatal(err)
	}

	koboldArguments := runtime.backendFamilies[proxy.BackendModeKobold].TextBackend.(*kobold.Manager).LaunchArguments()
	expectConsecutive(t, koboldArguments, "--port", "47001")
	expectConsecutive(t, koboldArguments, "--queuelimit", "7")
	llamaArguments, err := runtime.backendFamilies[proxy.BackendModeLlamaSDCPP].TextBackend.(*native.Manager).LaunchArguments("text.kcpps")
	if err != nil {
		t.Fatal(err)
	}
	expectConsecutive(t, llamaArguments, "--port", "47002")
	for _, arguments := range [][]string{koboldArguments, llamaArguments} {
		if !slices.Contains(arguments, "--changed") {
			t.Errorf("arguments %v lack the changed extra_args", arguments)
		}
	}
}

func expectConsecutive(t *testing.T, arguments []string, flag string, value string) {
	t.Helper()
	if index := slices.Index(arguments, flag); index < 0 || index+1 == len(arguments) || arguments[index+1] != value {
		t.Errorf("arguments %v lack %s %s", arguments, flag, value)
	}
}

func TestSharedAndSeparateBackendsFollowTheSameInstallation(t *testing.T) {
	cfg := separateBackendTestConfig(t)
	cfg.Models.ConfigDir = t.TempDir()
	cfg.Kobold.BackendURL, cfg.Llama.BackendURL, cfg.SDCPP.BackendURL, cfg.WhisperCPP.BackendURL = dynamicLoopbackURL, dynamicLoopbackURL, dynamicLoopbackURL, dynamicLoopbackURL
	if err := os.WriteFile(filepath.Join(cfg.Models.ConfigDir, "text.kcpps"), []byte(`{"model_param":"text.gguf"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	assembly := fixedBackendAssembly(cfg)
	profiles := assembly.profiles
	families, _, err := assembly.create()
	if err != nil {
		t.Fatal(err)
	}
	separate, err := assembly.separateLlama("side", proxy.SeparatePoolWholeConfig)
	if err != nil {
		t.Fatal(err)
	}
	backends := []proxy.Backend{families[proxy.BackendModeLlamaSDCPP].TextBackend, separate}

	for _, backend := range backends {
		if err := backend.ReloadConfig(t.Context(), "text.kcpps"); err == nil || !strings.Contains(err.Error(), "no llama.cpp backend is installed on this node") {
			t.Fatalf("reload without an installed backend returned %v", err)
		}
	}
	missingBinary := filepath.Join(t.TempDir(), "installed-later")
	profiles.installations[backendkind.LlamaServer].Select(backendlaunch.Installation{ID: "b1", BinaryPath: missingBinary})
	for _, backend := range backends {
		if err := backend.ReloadConfig(t.Context(), "text.kcpps"); err == nil || !strings.Contains(err.Error(), "installed-later") {
			t.Fatalf("reload with a selected backend returned %v, want it to launch %s", err, missingBinary)
		}
	}
}
