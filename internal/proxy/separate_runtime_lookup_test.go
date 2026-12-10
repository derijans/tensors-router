package proxy

import (
	"testing"
)

func TestSeparatePoolRuntimesServingSplitsEmbeddingsFromWholeConfig(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeKobold}, map[string]string{
		"mixed":  koboldMixedSeparateConfig,
		"talker": koboldChatConfig,
	}, withSeparateOverrides(t, "mixed", "talker"))
	node.mustPost(t, "/v1/chat/completions", `{"model":"talker","messages":[]}`)
	node.mustPost(t, "/v1/chat/completions", `{"model":"mixed","messages":[]}`)
	node.mustPost(t, "/v1/embeddings", `{"model":"mixed","input":"x"}`)

	wholeConfig := backendsOf(node.service.separatePoolRuntimesServing(readinessText))
	embeddings := backendsOf(node.service.separatePoolRuntimesServing(readinessEmbeddings))
	image := backendsOf(node.service.separatePoolRuntimesServing(readinessImage))

	mixed := node.factory.builtFor("mixed")
	talker := node.factory.onlyBuiltFor("talker")
	if len(mixed) != 2 || len(wholeConfig) != 2 || wholeConfig[0] != Backend(mixed[0]) || wholeConfig[1] != Backend(talker) {
		t.Fatalf("whole-config runtimes %v not the two whole-config entries in name order (built %v)", wholeConfig, node.factory.builtNames())
	}
	if len(embeddings) != 1 || embeddings[0] != Backend(mixed[1]) {
		t.Fatalf("embeddings runtimes %v, want only the embeddings component", embeddings)
	}
	if len(image) != 2 || image[0] != wholeConfig[0] || image[1] != wholeConfig[1] {
		t.Fatalf("image readiness must see whole-config entries: %v", image)
	}
}

func TestSeparatePoolRuntimesServingWithoutPool(t *testing.T) {
	service := &Service{}
	if runtimes := service.separatePoolRuntimesServing(readinessText); runtimes != nil {
		t.Fatalf("runtimes %v without a pool", runtimes)
	}
}

func backendsOf(runtimes []*backendRuntime) []Backend {
	backends := make([]Backend, 0, len(runtimes))
	for _, runtime := range runtimes {
		backends = append(backends, runtime.backend)
	}
	return backends
}
