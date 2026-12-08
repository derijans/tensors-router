package cluster

import (
	"testing"

	"tensors-router/internal/catalog"
)

func TestRegistryEmbeddingSelectorSkipsDecisionOnlyModels(t *testing.T) {
	registry := NewRegistry(RoleMaster, "master", "http://master")
	decisionOnly := testModel("clef", "master", "clef-hash", "clef-config", SourceMaster)
	decisionOnly.Capabilities.Decisions = &catalog.DecisionCapability{Type: "clef"}
	graniteSwitch := testModel("granite", "master", "granite-hash", "granite-config", SourceMaster)
	graniteSwitch.Capabilities.Decisions = &catalog.DecisionCapability{Type: "granite-switch", GeneratesText: true}
	if err := registry.UpdateLocal([]Model{decisionOnly, graniteSwitch}); err != nil {
		t.Fatal(err)
	}
	if registry.HasEmbeddingModel("clef") {
		t.Fatal("a decision-only model was offered for embeddings")
	}
	if !registry.HasEmbeddingModel("granite") {
		t.Fatal("a text-generating decision model lost embeddings")
	}
}
