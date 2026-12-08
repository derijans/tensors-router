package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	routerbenchmark "tensors-router/internal/benchmark"
	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

func TestOllamaTagsHideDecisionOnlyModels(t *testing.T) {
	service, _ := newDecisionTestService(t, map[string]string{"clef": decisionOnlyConfig, "granite": textDecisionConfig})

	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/tags", nil))

	if recorder.Code != http.StatusOK || strings.Contains(recorder.Body.String(), `"name":"clef"`) || !strings.Contains(recorder.Body.String(), `"name":"granite"`) {
		t.Fatalf("tags status=%d body=%s, want granite listed and clef hidden", recorder.Code, recorder.Body.String())
	}
}

func TestOllamaCapabilitiesDoNotClaimCompletionForDecisionOnlyModels(t *testing.T) {
	model := cluster.Model{HasLLM: true, Capabilities: catalog.Capabilities{Decisions: &catalog.DecisionCapability{Type: "clef"}}}
	for _, capability := range ollamaCapabilities(model) {
		if capability == "completion" {
			t.Fatalf("decision-only model advertises completion: %v", ollamaCapabilities(model))
		}
	}
}

func TestBenchmarkSkipsTextGenerationForDecisionOnlyModels(t *testing.T) {
	runner := &benchmarkRunner{}
	model := catalog.Model{ID: "clef", BackendMode: BackendModeLlamaSDCPP, HasLLM: true, Capabilities: catalog.Capabilities{Decisions: &catalog.DecisionCapability{Type: "clef"}}}
	for _, section := range []string{routerbenchmark.SectionLLM, routerbenchmark.SectionEmbed} {
		metrics := runner.benchmarkMetrics(context.Background(), routerbenchmark.RunRequest{Iterations: 1}, model, section)
		if len(metrics) != 1 || metrics[0].Status != routerbenchmark.StatusSkipped {
			t.Fatalf("section %s benchmarked a decision-only model: %#v", section, metrics)
		}
	}
}

func TestGuardianEligibilityExcludesDecisionOnlyModels(t *testing.T) {
	model := cluster.Model{HasLLM: true, HasMultimodal: true, Capabilities: catalog.Capabilities{Decisions: &catalog.DecisionCapability{Type: "clef"}}}
	if guardianEligible(model) {
		t.Fatal("a decision-only model with an mmproj is guardian-eligible")
	}
	model.Capabilities.Decisions.GeneratesText = true
	if !guardianEligible(model) {
		t.Fatal("a text-generating decision model with an mmproj lost guardian eligibility")
	}
}

func TestDecisionOnlyModelHasNoGuardianTakeover(t *testing.T) {
	harness := newGuardianHarness(t, false)
	harness.assign(harness.clusterGuardian())
	if _, found := harness.service.guardianForTextOnlyModel("plain"); !found {
		t.Fatal("harness guardian is not assigned to the plain model")
	}
	plain := testClusterModel("plain", harness.service.nodeID, "plain-weights", "config-a", cluster.SourceLocal)
	plain.Capabilities.Decisions = &catalog.DecisionCapability{Type: "clef"}
	vision := testClusterModel("vision", harness.service.nodeID, "vision-weights", "config-b", cluster.SourceLocal)
	vision.HasMultimodal = true
	if err := harness.service.registry.UpdateLocal([]cluster.Model{plain, vision}); err != nil {
		t.Fatal(err)
	}
	if guardian, found := harness.service.guardianForTextOnlyModel("plain"); found {
		t.Fatalf("decision-only model has guardian %q", guardian)
	}
}
