package catalog

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tensors-router/internal/gguf"
)

type fakeDecisionReader struct {
	decisionType string
	calls        int
}

func (reader *fakeDecisionReader) read(string) (gguf.ModelFile, error) {
	reader.calls++
	if reader.decisionType == "" {
		return gguf.ModelFile{}, errors.New("not a gguf")
	}
	return gguf.ModelFile{Metadata: gguf.Metadata{DecisionType: reader.decisionType}}, nil
}

type decisionFixture struct {
	t         *testing.T
	dir       string
	modelPath string
	reader    *fakeDecisionReader
	catalog   *Catalog
}

func newDecisionFixture(t *testing.T, detectedType string, settings map[string]any) *decisionFixture {
	t.Helper()
	fixture := &decisionFixture{t: t, dir: t.TempDir(), reader: &fakeDecisionReader{decisionType: detectedType}}
	fixture.modelPath = filepath.Join(fixture.dir, "decision.gguf")
	if err := os.WriteFile(fixture.modelPath, []byte("GGUF"), 0o644); err != nil {
		t.Fatal(err)
	}
	config := map[string]any{"backend_mode": "llama_sdcpp", "model_param": fixture.modelPath}
	for key, value := range settings {
		config[key] = value
	}
	content, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fixture.dir, "decision.kcpps"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	fixture.catalog = New(fixture.dir)
	fixture.catalog.decisionTypes = newDecisionTypeCache(fixture.reader.read)
	return fixture
}

func (fixture *decisionFixture) model() Model {
	fixture.t.Helper()
	if err := fixture.catalog.Refresh(); err != nil {
		fixture.t.Fatal(err)
	}
	model, ok, err := fixture.catalog.Resolve("decision")
	if err != nil || !ok {
		fixture.t.Fatalf("resolve decision: ok=%v err=%v", ok, err)
	}
	return model
}

func TestDecisionOnlyGGUFServesDecisionsButNotGeneration(t *testing.T) {
	model := newDecisionFixture(t, "clef", nil).model()
	if !model.Capabilities.ServesDecisions() {
		t.Fatalf("clef model does not serve decisions: %#v", model.Capabilities.Decisions)
	}
	if model.Capabilities.GeneratesText(model.HasLLM) || !model.Capabilities.ServesOnlyDecisions(model.HasLLM) {
		t.Fatal("a decision-only model keeps chat routing")
	}
	if !model.HasLLM {
		t.Fatal("a decision model still needs the primary text runtime")
	}
}

func TestGraniteSwitchServesDecisionsAndGeneration(t *testing.T) {
	model := newDecisionFixture(t, "granite-switch", nil).model()
	if !model.Capabilities.ServesDecisions() || !model.Capabilities.GeneratesText(model.HasLLM) || model.Capabilities.ServesOnlyDecisions(model.HasLLM) {
		t.Fatalf("granite-switch capability=%#v", model.Capabilities.Decisions)
	}
}

func TestUnknownOrUnreadableDecisionTypeIsNotADecisionModel(t *testing.T) {
	for name, detectedType := range map[string]string{"unknown upstream type": "future-decider", "unreadable file": ""} {
		t.Run(name, func(t *testing.T) {
			model := newDecisionFixture(t, detectedType, nil).model()
			if model.Capabilities.Decisions != nil || !model.Capabilities.GeneratesText(model.HasLLM) {
				t.Fatalf("capability=%#v, want a plain text model", model.Capabilities.Decisions)
			}
		})
	}
}

func TestDecisionTypeNoneSkipsDetection(t *testing.T) {
	fixture := newDecisionFixture(t, "clef", map[string]any{"decision_type": "none"})
	model := fixture.model()
	if model.Capabilities.Decisions != nil {
		t.Fatalf("decision_type none kept capability %#v", model.Capabilities.Decisions)
	}
	if fixture.reader.calls != 0 {
		t.Fatalf("reader called %d times for an explicit override", fixture.reader.calls)
	}
}

func TestDecisionTypeOverrideAppliesWithoutReadableGGUF(t *testing.T) {
	fixture := newDecisionFixture(t, "", map[string]any{"decision_type": "lfm2-d1"})
	model := fixture.model()
	if model.Capabilities.Decisions == nil || model.Capabilities.Decisions.Type != "lfm2-d1" {
		t.Fatalf("capability=%#v, want lfm2-d1", model.Capabilities.Decisions)
	}
	if fixture.reader.calls != 0 {
		t.Fatalf("reader called %d times for an explicit override", fixture.reader.calls)
	}
}

func TestUnknownDecisionTypeOverrideFailsTheModel(t *testing.T) {
	model := newDecisionFixture(t, "clef", map[string]any{"decision_type": "bogus"}).model()
	if model.AssetState != "failed" || model.AssetFailure != `decision_type "bogus" is not a llama.cpp decision type` {
		t.Fatalf("asset state=%q failure=%q, want the unknown override to fail the model", model.AssetState, model.AssetFailure)
	}
}

func TestDecisionTypeCacheRereadsOnlyChangedFiles(t *testing.T) {
	fixture := newDecisionFixture(t, "clef", nil)
	fixture.model()
	fixture.model()
	if fixture.reader.calls != 1 {
		t.Fatalf("reader calls=%d for an unchanged file, want 1", fixture.reader.calls)
	}
	fixture.reader.decisionType = "granite-switch"
	touched := time.Now().Add(time.Minute)
	if err := os.Chtimes(fixture.modelPath, touched, touched); err != nil {
		t.Fatal(err)
	}
	model := fixture.model()
	if fixture.reader.calls != 2 || model.Capabilities.Decisions == nil || model.Capabilities.Decisions.Type != "granite-switch" {
		t.Fatalf("calls=%d capability=%#v, want the replaced GGUF reread", fixture.reader.calls, model.Capabilities.Decisions)
	}
}

func TestKnownDecisionTypesMirrorUpstream(t *testing.T) {
	types := KnownDecisionTypes()
	if len(types) != 17 || types[0] != "openjev" || types[16] != "cloudflare-clef-omni" {
		t.Fatalf("known decision types=%v", types)
	}
	types[0] = "mutated"
	if KnownDecisionTypes()[0] != "openjev" {
		t.Fatal("KnownDecisionTypes exposes its backing array")
	}
}

func TestCloneModelCopiesDecisionCapability(t *testing.T) {
	original := Model{Capabilities: Capabilities{Decisions: &DecisionCapability{Type: "clef"}}}
	cloned := cloneModel(original)
	cloned.Capabilities.Decisions.Type = "lev"
	if original.Capabilities.Decisions.Type != "clef" {
		t.Fatal("cloned model shares the decision capability")
	}
}
