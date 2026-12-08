package proxy

import (
	"net/http"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

type vllmDecisionPathModel struct {
	name         string
	task         string
	capabilities catalog.Capabilities
}

func (model vllmDecisionPathModel) profiles() map[string]textPathProfile {
	catalogModel := catalog.Model{BackendMode: BackendModeVLLM, VLLMTask: model.task, HasLLM: true, HasEmbeddings: true, Capabilities: model.capabilities}
	clusterModel := cluster.Model{BackendMode: BackendModeVLLM, VLLMTask: model.task, HasLLM: true, HasEmbeddings: true, Capabilities: model.capabilities}
	return map[string]textPathProfile{
		"catalog": catalogTextPathProfile(catalogModel, BackendModeVLLM),
		"cluster": clusterTextPathProfile(clusterModel),
	}
}

func TestVLLMDecisionPathsFollowCapabilityAndTaskFamily(t *testing.T) {
	nextToken := vllmDecisionPathModel{"next-token generate", "generate", decisionCapabilities("next-token", true)}
	decisionThree := vllmDecisionPathModel{"d3 pooling", "pooling", decisionCapabilities("d3", false)}
	plainGenerate := vllmDecisionPathModel{"plain generate", "generate", catalog.Capabilities{LLM: true}}
	cases := []struct {
		model vllmDecisionPathModel
		path  string
		want  bool
	}{
		{nextToken, pathSystemOne, true},
		{nextToken, pathDecisions, true},
		{nextToken, "/v1/chat/completions", true},
		{decisionThree, pathSystemOne, true},
		{decisionThree, pathDecisions, false},
		{decisionThree, "/v1/chat/completions", false},
		{plainGenerate, pathSystemOne, false},
		{plainGenerate, pathDecisions, false},
	}
	for _, testCase := range cases {
		for profileName, profile := range testCase.model.profiles() {
			if got := profile.supportsOpenAIPath(testCase.path); got != testCase.want {
				t.Errorf("%s %s model on %s: got %t want %t", profileName, testCase.model.name, testCase.path, got, testCase.want)
			}
		}
	}
}

func TestVLLMAllowlistAdmitsDecisionRoutesOnlyByPost(t *testing.T) {
	for _, path := range []string{pathSystemOne, pathDecisions} {
		if !vllmInferenceAllowed(http.MethodPost, path) {
			t.Errorf("POST %s blocked by the vLLM allowlist", path)
		}
		if vllmInferenceAllowed(http.MethodGet, path) {
			t.Errorf("GET %s allowed by the vLLM allowlist", path)
		}
	}
}

func TestOnlySystemOneIsSelectorlessDecisionPath(t *testing.T) {
	if !selectorlessDecisionPath(pathSystemOne) {
		t.Error("/v1/systemone lost selectorless model choice")
	}
	if selectorlessDecisionPath(pathDecisions) {
		t.Error("/v1/decisions chose a model without a selector")
	}
}
