package proxy

import (
	"testing"

	"tensors-router/internal/catalog"
)

func TestRuntimeSupportsTheConfigItIsCurrentlyLoading(t *testing.T) {
	runtime := &backendRuntime{state: newActiveConfigState(), mode: BackendModeKobold}
	profile := catalog.ChatTemplateProfile{}

	runtime.state.switching = true
	runtime.state.filename = "previous.kcpps"
	runtime.state.pendingFilename = "wanted.kcpps"

	if !activeRuntimeSupportsConfig(runtime, "wanted.kcpps", profile) {
		t.Fatal("a runtime loading wanted.kcpps must report that it supports wanted.kcpps")
	}
	if activeRuntimeSupportsConfig(runtime, "unrelated.kcpps", profile) {
		t.Fatal("a runtime loading wanted.kcpps must not claim to support an unrelated config")
	}
}

func TestPendingConfigIsClearedAfterSwitch(t *testing.T) {
	runtime := &backendRuntime{state: newActiveConfigState(), mode: BackendModeKobold}
	profile := catalog.ChatTemplateProfile{}

	runtime.state.switching = false
	runtime.state.filename = "wanted.kcpps"
	runtime.state.pendingFilename = ""

	if !activeRuntimeSupportsConfig(runtime, "wanted.kcpps", profile) {
		t.Fatal("a settled runtime must support the config it holds")
	}
	if activeRuntimeSupportsConfig(runtime, "previous.kcpps", profile) {
		t.Fatal("a settled runtime must not support a config it no longer holds")
	}
}

func TestSwitchingRuntimeWithoutPendingTargetSupportsNothing(t *testing.T) {
	runtime := &backendRuntime{state: newActiveConfigState(), mode: BackendModeKobold}
	profile := catalog.ChatTemplateProfile{}

	runtime.state.switching = true
	runtime.state.filename = "previous.kcpps"
	runtime.state.pendingFilename = ""

	if activeRuntimeSupportsConfig(runtime, "previous.kcpps", profile) {
		t.Fatal("a runtime mid-switch must not still claim the config it is replacing")
	}
}

func TestSwitchingRuntimeReportsNoSiblings(t *testing.T) {
	profile := catalog.ChatTemplateProfileForConfig([]byte(`{"model_param":"chat.gguf","jinja_kwargs":{"enable_thinking":true}}`), catalog.RequestProfilePolicy{})
	models := []catalog.Model{{Filename: "held.kcpps", ChatTemplate: profile}, {Filename: "sibling.kcpps", ChatTemplate: profile}}
	state := newActiveConfigState()
	state.filename = "held.kcpps"
	applyPhysicalLoadProfileLocked(state, "held.kcpps", profile, readinessText)

	if siblings := siblingConfigsServedBy(state, models); len(siblings) != 1 || siblings[0] != "sibling.kcpps" {
		t.Fatalf("siblings of a settled runtime = %v, want sibling.kcpps", siblings)
	}
	state.switching = true
	state.pendingFilename = "unrelated.kcpps"
	if siblings := siblingConfigsServedBy(state, models); len(siblings) != 0 {
		t.Fatalf("siblings = %v, want none while the held config is being replaced", siblings)
	}
}
