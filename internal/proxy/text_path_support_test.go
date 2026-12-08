package proxy

import (
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

type textPathModel struct {
	name         string
	mode         string
	hasLLM       bool
	capabilities catalog.Capabilities
}

func (model textPathModel) profiles() map[string]textPathProfile {
	catalogModel := catalog.Model{BackendMode: model.mode, HasLLM: model.hasLLM, Capabilities: model.capabilities}
	clusterModel := cluster.Model{BackendMode: model.mode, HasLLM: model.hasLLM, Capabilities: model.capabilities}
	return map[string]textPathProfile{
		"catalog": catalogTextPathProfile(catalogModel, BackendModeKobold),
		"cluster": clusterTextPathProfile(clusterModel),
	}
}

func decisionCapabilities(decisionType string, generatesText bool) catalog.Capabilities {
	return catalog.Capabilities{LLM: true, Decisions: &catalog.DecisionCapability{Type: decisionType, GeneratesText: generatesText}}
}

func TestTextPathProfileKeepsDecisionModelsOffGenerationPaths(t *testing.T) {
	decisionOnly := textPathModel{"decision-only", BackendModeLlamaSDCPP, true, decisionCapabilities("clef", false)}
	graniteSwitch := textPathModel{"granite-switch", BackendModeLlamaSDCPP, true, decisionCapabilities("granite-switch", true)}
	plain := textPathModel{"plain", BackendModeLlamaSDCPP, true, catalog.Capabilities{LLM: true}}
	koboldDecision := textPathModel{"kobold decision", BackendModeKobold, true, decisionCapabilities("clef", false)}
	generationPaths := []string{"/v1/chat/completions", "/v1/responses", "/v1/messages", "/v1/completions", pathEmbeddings, pathOllamaGenerate, pathOllamaChat}

	cases := []struct {
		model textPathModel
		paths []string
		want  bool
	}{
		{decisionOnly, generationPaths, false},
		{decisionOnly, []string{pathSystemOne}, true},
		{decisionOnly, []string{pathDecisions}, false},
		{graniteSwitch, append([]string{pathSystemOne}, generationPaths...), true},
		{plain, []string{pathSystemOne, pathDecisions}, false},
		{plain, generationPaths, true},
		{koboldDecision, append([]string{pathSystemOne}, generationPaths...), false},
	}
	for _, testCase := range cases {
		for profileName, profile := range testCase.model.profiles() {
			for _, path := range testCase.paths {
				if got := profile.supportsOpenAIPath(path); got != testCase.want {
					t.Errorf("%s %s model on %s: got %t want %t", profileName, testCase.model.name, path, got, testCase.want)
				}
			}
		}
	}
}

func TestCatalogTextPathProfileUsesDefaultModeForDecisionTable(t *testing.T) {
	model := catalog.Model{HasLLM: true, Capabilities: decisionCapabilities("clef", false)}
	if !catalogTextPathProfile(model, BackendModeLlamaSDCPP).supportsOpenAIPath(pathSystemOne) {
		t.Fatal("a config without backend_mode lost decision routing under a llama_sdcpp default")
	}
	if catalogTextPathProfile(model, BackendModeKobold).supportsOpenAIPath(pathSystemOne) {
		t.Fatal("a config without backend_mode served decisions under a kobold default")
	}
}
