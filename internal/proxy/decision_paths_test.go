package proxy

import (
	"testing"

	"tensors-router/internal/catalog"
)

func TestModelServesDecisionPathFollowsBackendTable(t *testing.T) {
	clef := catalog.Capabilities{Decisions: &catalog.DecisionCapability{Type: "clef"}}
	cases := []struct {
		name         string
		mode         string
		capabilities catalog.Capabilities
		path         string
		want         bool
	}{
		{"llama decision model on systemone", BackendModeLlamaSDCPP, clef, pathSystemOne, true},
		{"llama decision model on decisions", BackendModeLlamaSDCPP, clef, pathDecisions, false},
		{"kobold decision model on systemone", BackendModeKobold, clef, pathSystemOne, false},
		{"llama text model on systemone", BackendModeLlamaSDCPP, catalog.Capabilities{LLM: true}, pathSystemOne, false},
		{"llama decision model on chat", BackendModeLlamaSDCPP, clef, "/v1/chat/completions", false},
	}
	for _, testCase := range cases {
		if got := modelServesDecisionPath(testCase.mode, testCase.capabilities, testCase.path); got != testCase.want {
			t.Fatalf("%s: got %t want %t", testCase.name, got, testCase.want)
		}
	}
}

func TestDecisionPathsAreTextInferenceRoutesThatNeedAModel(t *testing.T) {
	for _, path := range []string{pathSystemOne, pathDecisions} {
		if !isDecisionPath(path) || !isTextInferencePath(path) || !textPathRequiresModel(path) {
			t.Fatalf("%s: decision=%t inference=%t requires model=%t", path, isDecisionPath(path), isTextInferencePath(path), textPathRequiresModel(path))
		}
	}
	if isDecisionPath("/v1/chat/completions") {
		t.Fatal("chat completions classified as a decision path")
	}
}
