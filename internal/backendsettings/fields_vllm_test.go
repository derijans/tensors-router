package backendsettings

import (
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/config"
)

const (
	allowUnverifiedKey = "vllm.allow_unverified_install"
	indexKey           = "vllm.unverified_index_url"
)

func TestTheVLLMOptInIsInheritedUntilItIsStored(t *testing.T) {
	ctx := t.Context()
	store := newTestStore(t)
	file := fileConfig(t)
	enabledManager(t, store, file)
	if _, err := store.writer.ExecContext(ctx, "DELETE FROM backend_settings WHERE key LIKE 'vllm.%'"); err != nil {
		t.Fatal(err)
	}
	file.VLLM.AllowUnverifiedInstall = true
	file.VLLM.UnverifiedIndexURL = "https://mirror.example/simple"
	manager := openManager(t, store, file)
	if effective := manager.Effective().VLLM; !effective.AllowUnverifiedInstall || effective.UnverifiedIndexURL != file.VLLM.UnverifiedIndexURL {
		t.Fatalf("a database from before these settings ignores config.yaml: %+v", effective)
	}
	outcome, err := manager.Change(ctx, Values{allowUnverifiedKey: "false"})
	if err != nil {
		t.Fatalf("the opt-in cannot be withdrawn while an index is set: %v", err)
	}
	if manager.Effective().VLLM.AllowUnverifiedInstall || openManager(t, store, file).Effective().VLLM.AllowUnverifiedInstall {
		t.Fatal("config.yaml overrides a stored value")
	}
	if len(outcome.PendingRouterRestart) != 0 || len(BackendsRestartedFor(Values{allowUnverifiedKey: "", indexKey: ""})) != 0 {
		t.Fatalf("an install setting asks for a restart: %+v", outcome)
	}
}

func TestUnusableVLLMSettingsAreNotStored(t *testing.T) {
	manager := enabledManager(t, newTestStore(t), fileConfig(t))
	for key, values := range map[string][]string{
		allowUnverifiedKey:                {"maybe"},
		"vllm.unverified_vllm_version":    {"latest", ">=0.34", "0.36.0.dev1", "0.36.0 --index-url=x"},
		"vllm.unverified_python_version":  {"python3", "3", "3.12; rm"},
		indexKey:                          {"file:///tmp/wheels", "mirror.example/simple", "https://user:hunter2@mirror.example/simple", "https://token@mirror.example/simple"},
		"vllm.unverified_extra_index_url": {"ftp://mirror.example", "http://user:hunter2@mirror.example"},
	} {
		for _, value := range values {
			_, err := manager.Change(t.Context(), Values{key: value})
			if err == nil || !strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "hunter2") {
				t.Errorf("%s = %q: %v", key, value, err)
			}
		}
	}
	if _, err := manager.Change(t.Context(), Values{"vllm.unverified_vllm_version": " 0.34.0 ", "vllm.unverified_python_version": "3.12", indexKey: "http://10.0.0.5:3141/simple"}); err != nil {
		t.Fatal(err)
	}
	if got := manager.Effective().VLLM.UnverifiedVLLMVersion; got != "0.34.0" {
		t.Fatalf("version = %q", got)
	}
}

func TestAnIndexWithCredentialsStaysInTheConfigFile(t *testing.T) {
	const withCredentials = "https://user:hunter2@mirror.example/simple"
	store := newTestStore(t)
	file := fileConfig(t)
	file.VLLM.UnverifiedIndexURL = withCredentials
	manager := openManager(t, store, file)
	outcome, err := manager.Enable(t.Context())
	if err != nil {
		t.Fatalf("one address keeps backend management from being turned on: %v", err)
	}
	if !slices.Contains(outcome.NotImported, indexKey) {
		t.Errorf("not imported = %v", outcome.NotImported)
	}
	if _, stored := storedState(t, store).Values[indexKey]; stored {
		t.Error("the router database holds the credentials")
	}
	for _, manager := range []*Manager{manager, openManager(t, store, file)} {
		if got := manager.Effective().VLLM.UnverifiedIndexURL; got != withCredentials {
			t.Errorf("installs use %q", got)
		}
		if shown := shownValue(t, manager, indexKey); shown.Value != hiddenSecret || shown.FileValue != hiddenSecret {
			t.Errorf("shown = %+v", shown)
		}
	}
}

func changedVLLM(vllm config.VLLMConfig) config.VLLMConfig {
	vllm.AllowUnverifiedInstall = true
	vllm.UnverifiedVLLMVersion = "0.34.0"
	vllm.UnverifiedPythonVersion = "3.13"
	vllm.UnverifiedIndexURL = "https://mirror.example/simple"
	vllm.UnverifiedExtraIndexURL = "https://mirror.example/extra"
	return vllm
}
