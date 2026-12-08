package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/vllm"
)

type vllmDecisionFixture struct {
	t        *testing.T
	dir      string
	snapshot string
	catalog  *Catalog
}

func newVLLMDecisionFixture(t *testing.T, architecture string, vllmSection map[string]any, settings map[string]any) *vllmDecisionFixture {
	t.Helper()
	fixture := &vllmDecisionFixture{t: t, dir: t.TempDir()}
	fixture.snapshot = filepath.Join(fixture.dir, "snapshot")
	if err := os.Mkdir(fixture.snapshot, 0o700); err != nil {
		t.Fatal(err)
	}
	if architecture != "" {
		fixture.writeSnapshotFile("config.json", `{"architectures":["`+architecture+`"]}`)
	}
	section := map[string]any{"snapshot": map[string]any{"path": "snapshot", "tree_digest": strings.Repeat("a", 64)}}
	for key, value := range vllmSection {
		section[key] = value
	}
	config := map[string]any{"backend_mode": "vllm", "vllm": section}
	for key, value := range settings {
		config[key] = value
	}
	content, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fixture.dir, "decision.kcpps"), content, 0o600); err != nil {
		t.Fatal(err)
	}
	fixture.catalog = New(fixture.dir)
	return fixture
}

func (fixture *vllmDecisionFixture) writeSnapshotFile(name string, content string) {
	fixture.t.Helper()
	if err := os.WriteFile(filepath.Join(fixture.snapshot, name), []byte(content), 0o600); err != nil {
		fixture.t.Fatal(err)
	}
}

func (fixture *vllmDecisionFixture) model() Model {
	fixture.t.Helper()
	if err := fixture.catalog.Refresh(); err != nil {
		fixture.t.Fatal(err)
	}
	models, err := fixture.catalog.List()
	if err != nil || len(models) != 1 {
		fixture.t.Fatalf("list: models=%d err=%v", len(models), err)
	}
	return models[0]
}

func TestVLLMGenerationConfigServesNextTokenDecisionsAndText(t *testing.T) {
	model := newVLLMDecisionFixture(t, "Qwen3_5ForConditionalGeneration", nil, nil).model()
	want := DecisionCapability{Type: "next-token", GeneratesText: true}
	if model.Capabilities.Decisions == nil || *model.Capabilities.Decisions != want {
		t.Fatalf("decisions=%#v, want %#v", model.Capabilities.Decisions, want)
	}
	if !model.Capabilities.GeneratesText(model.HasLLM) || model.Capabilities.ServesOnlyDecisions(model.HasLLM) {
		t.Fatal("a vLLM next-token decision model lost its chat lane")
	}
}

func TestVLLMDecisionThreePoolingConfigServesOnlyDecisions(t *testing.T) {
	fixture := newVLLMDecisionFixture(t, "Qwen3_5Model", map[string]any{"runner": "pooling"}, nil)
	fixture.writeSnapshotFile("decision_config.json", `{}`)
	model := fixture.model()
	want := DecisionCapability{Type: "d3"}
	if model.Capabilities.Decisions == nil || *model.Capabilities.Decisions != want {
		t.Fatalf("decisions=%#v, want %#v", model.Capabilities.Decisions, want)
	}
	if !model.Capabilities.ServesOnlyDecisions(model.HasLLM) {
		t.Fatal("a Decision 3.0 pooling model is not decision-only")
	}
}

func TestVLLMDecisionTypeNoneDisablesDetection(t *testing.T) {
	model := newVLLMDecisionFixture(t, "Qwen3_5ForConditionalGeneration", nil, map[string]any{"decision_type": "none"}).model()
	if model.Capabilities.Decisions != nil {
		t.Fatalf("decision_type none kept %#v", model.Capabilities.Decisions)
	}
}

func TestVLLMExplicitDecisionTypeSkipsSnapshotRead(t *testing.T) {
	model := newVLLMDecisionFixture(t, "", map[string]any{"task": "token_classify"}, map[string]any{"decision_type": "clef-flash"}).model()
	want := DecisionCapability{Type: "clef-flash"}
	if model.Capabilities.Decisions == nil || *model.Capabilities.Decisions != want {
		t.Fatalf("decisions=%#v, want %#v", model.Capabilities.Decisions, want)
	}
}

func TestVLLMDecisionTypeOnForeignTaskFamilyIsNotServed(t *testing.T) {
	model := newVLLMDecisionFixture(t, "Qwen3_5ForConditionalGeneration", nil, map[string]any{"decision_type": "d3"}).model()
	if model.Capabilities.Decisions != nil || model.AssetState == "failed" {
		t.Fatalf("d3 on a generate runner: decisions=%#v state=%q", model.Capabilities.Decisions, model.AssetState)
	}
}

func TestVLLMLogitsLogprobsModeDropsNextTokenReadout(t *testing.T) {
	section := map[string]any{"serve_args": []string{"--logprobs-mode", "raw_logits"}}
	model := newVLLMDecisionFixture(t, "Gemma4ForConditionalGeneration", section, nil).model()
	if model.Capabilities.Decisions != nil {
		t.Fatalf("raw_logits kept %#v", model.Capabilities.Decisions)
	}
}

func TestVLLMUnknownDecisionTypeFailsTheConfig(t *testing.T) {
	model := newVLLMDecisionFixture(t, "Qwen3_5ForConditionalGeneration", nil, map[string]any{"decision_type": "openjev"}).model()
	if model.AssetState != "failed" || !strings.Contains(model.AssetFailure, "next-token") || model.Capabilities.Decisions != nil {
		t.Fatalf("state=%q failure=%q decisions=%#v, want a failure naming the vLLM strategies", model.AssetState, model.AssetFailure, model.Capabilities.Decisions)
	}
}

func TestVLLMUnservedArchitectureIsNotADecisionModel(t *testing.T) {
	for _, architecture := range []string{"ValenQwenForDecisionMaking", "Qwen3_5ForCausalLM"} {
		model := newVLLMDecisionFixture(t, architecture, nil, nil).model()
		if model.Capabilities.Decisions != nil || model.AssetState == "failed" {
			t.Fatalf("%s: decisions=%#v state=%q", architecture, model.Capabilities.Decisions, model.AssetState)
		}
	}
}

func TestVLLMDecisionDetectionReadsAnUnchangedConfigOnce(t *testing.T) {
	fixture := newVLLMDecisionFixture(t, "Qwen3_5ForConditionalGeneration", nil, nil)
	reads := 0
	fixture.catalog.vllmArchitectures = newVLLMArchitectureCache(func(configPath string) (string, error) {
		reads++
		return vllm.ReadConfigArchitecture(configPath)
	})
	for range 2 {
		if fixture.model().Capabilities.Decisions == nil {
			t.Fatal("snapshot was not detected")
		}
	}
	if reads != 1 {
		t.Fatalf("config.json read %d times across two refreshes, want 1", reads)
	}
}

func TestVLLMDecisionDetectionFollowsSnapshotChanges(t *testing.T) {
	fixture := newVLLMDecisionFixture(t, "Qwen3_5ForConditionalGeneration", nil, nil)
	if fixture.model().Capabilities.Decisions == nil {
		t.Fatal("initial snapshot was not detected")
	}
	fixture.writeSnapshotFile("config.json", `{"architectures":["ValenQwenForDecisionMaking"],"model_type":"valen"}`)
	if decisions := fixture.model().Capabilities.Decisions; decisions != nil {
		t.Fatalf("rewritten config.json kept stale %#v", decisions)
	}
}
