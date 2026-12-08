package proxy

import (
	"encoding/json"
	"strings"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
	"tensors-router/internal/cook"
)

func TestValidateDecisionTypeRejectsUnknownTypes(t *testing.T) {
	group := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindText}}}
	llama := cookNodeFacts{backendMode: BackendModeLlamaSDCPP}

	for _, rejected := range []string{`"bogus"`, `"Clef"`, `7`} {
		issues := validateDecisionType(group, llama, cook.Options{"decision_type": json.RawMessage(rejected)})
		if len(issues) != 1 || issues[0].Code != "unknown_decision_type" || issues[0].Field != "decision_type" || issues[0].Severity != "error" {
			t.Fatalf("decision_type %s was not rejected: %#v", rejected, issues)
		}
	}
	for _, accepted := range []string{`"auto"`, `"none"`, `"clef"`, `""`} {
		if issues := validateDecisionType(group, llama, cook.Options{"decision_type": json.RawMessage(accepted)}); len(issues) != 0 {
			t.Fatalf("decision_type %s was rejected: %#v", accepted, issues)
		}
	}
	if issues := validateDecisionType(group, llama, cook.Options{}); len(issues) != 0 {
		t.Fatalf("missing decision_type was rejected: %#v", issues)
	}
}

func TestValidateDecisionTypeAcceptsOnlyTheGroupBackendTypes(t *testing.T) {
	group := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindText}}}
	vllm := cookNodeFacts{backendMode: BackendModeVLLM}
	llama := cookNodeFacts{backendMode: BackendModeLlamaSDCPP}

	for _, accepted := range []string{`"auto"`, `"none"`, `"next-token"`, `"d3"`} {
		if issues := validateDecisionType(group, vllm, cook.Options{"decision_type": json.RawMessage(accepted)}); len(issues) != 0 {
			t.Fatalf("vLLM decision_type %s was rejected: %#v", accepted, issues)
		}
	}
	issues := validateDecisionType(group, vllm, cook.Options{"decision_type": json.RawMessage(`"clef"`)})
	if len(issues) != 1 || issues[0].Code != "unknown_decision_type" || !strings.Contains(issues[0].Message, "next-token") || strings.Contains(issues[0].Message, "openjev") {
		t.Fatalf("llama.cpp type on a vLLM group: %#v, want one issue listing only vLLM types", issues)
	}
	if issues := validateDecisionType(group, llama, cook.Options{"decision_type": json.RawMessage(`"d3"`)}); len(issues) != 1 {
		t.Fatalf("vLLM type on a llama.cpp group: %#v, want one issue", issues)
	}
}

func TestValidateKoboldDecisionModelRefusesDecisionOnlyTextModels(t *testing.T) {
	clef := &catalog.DecisionCapability{Type: "clef"}
	granite := &catalog.DecisionCapability{Type: "granite-switch", GeneratesText: true}
	configText := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindText, Source: cook.SourceConfig, ModelID: "decider"}}}
	fileText := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindText, Source: cook.SourceFile, FilePath: "/models/decider.gguf"}}}
	fileEmbeddings := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindEmbeddings, Source: cook.SourceFile, FilePath: "/models/decider.gguf"}}}
	sourceModel := func(decision *catalog.DecisionCapability) []cluster.Model {
		return []cluster.Model{{LocalID: "decider", HasLLM: true, Capabilities: catalog.Capabilities{Decisions: decision}}}
	}
	rawFile := func(decision *catalog.DecisionCapability) func(string) *catalog.DecisionCapability {
		return func(path string) *catalog.DecisionCapability {
			if path != "/models/decider.gguf" {
				t.Fatalf("decision type read from %q", path)
			}
			return decision
		}
	}
	cases := []struct {
		name    string
		group   cookGroup
		fact    cookNodeFacts
		refused bool
	}{
		{"kobold config decision-only", configText, cookNodeFacts{backendMode: BackendModeKobold, models: sourceModel(clef)}, true},
		{"kobold file decision-only", fileText, cookNodeFacts{backendMode: BackendModeKobold, rawFileDecision: rawFile(clef)}, true},
		{"kobold config granite-switch", configText, cookNodeFacts{backendMode: BackendModeKobold, models: sourceModel(granite)}, false},
		{"kobold file granite-switch", fileText, cookNodeFacts{backendMode: BackendModeKobold, rawFileDecision: rawFile(granite)}, false},
		{"kobold config plain text", configText, cookNodeFacts{backendMode: BackendModeKobold, models: sourceModel(nil)}, false},
		{"kobold remote file", fileText, cookNodeFacts{backendMode: BackendModeKobold}, false},
		{"kobold decision embeddings file", fileEmbeddings, cookNodeFacts{backendMode: BackendModeKobold, rawFileDecision: rawFile(clef)}, false},
		{"llama config decision-only", configText, cookNodeFacts{backendMode: BackendModeLlamaSDCPP, models: sourceModel(clef)}, false},
		{"llama file decision-only", fileText, cookNodeFacts{backendMode: BackendModeLlamaSDCPP, rawFileDecision: rawFile(clef)}, false},
	}
	for _, testCase := range cases {
		issues := validateKoboldDecisionModel(testCase.group, testCase.fact)
		refused := len(issues) == 1 && issues[0].Code == "kobold_decision_model_unsupported" && issues[0].Severity == "error" &&
			issues[0].Field == "model_param" && issues[0].NodeID == "node-a" && strings.Contains(issues[0].Message, "backend_mode: llama_sdcpp")
		if refused != testCase.refused || (!testCase.refused && len(issues) != 0) {
			t.Fatalf("%s: issues=%#v, want refused=%t", testCase.name, issues, testCase.refused)
		}
	}
}
