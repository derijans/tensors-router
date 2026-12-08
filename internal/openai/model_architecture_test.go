package openai

import (
	"encoding/json"
	"strings"
	"testing"

	"tensors-router/internal/catalog"
)

func TestModelsResponseMarksOnlyDecisionModelsWithOutputModalities(t *testing.T) {
	response := ModelsResponseFromCatalog([]catalog.Model{
		{ID: "plain", HasLLM: true},
		{ID: "clef", HasLLM: true, Capabilities: catalog.Capabilities{Decisions: &catalog.DecisionCapability{Type: "clef"}}},
		{ID: "granite", HasLLM: true, Capabilities: catalog.Capabilities{Decisions: &catalog.DecisionCapability{Type: "granite-switch", GeneratesText: true}}},
	})
	encoded, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	want := []string{
		`{"id":"plain","object":"model","created":0,"owned_by":"koboldcpp"}`,
		`{"id":"clef","object":"model","created":0,"owned_by":"koboldcpp","architecture":{"output_modalities":["decisions"]}}`,
		`{"id":"granite","object":"model","created":0,"owned_by":"koboldcpp","architecture":{"output_modalities":["text","decisions"]}}`,
	}
	for _, record := range want {
		if !strings.Contains(text, record) {
			t.Fatalf("models response %s lacks %s", text, record)
		}
	}
}
