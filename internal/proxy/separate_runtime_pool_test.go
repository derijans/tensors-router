package proxy

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/cluster"
)

const koboldMixedSeparateConfig = `{"backend_mode":"kobold","model_param":"C:/models/text.gguf","embeddingsmodel":"C:/models/embed.gguf","run_embed_separate":true}`

func TestSeparatePoolKeepsWholeConfigAndEmbeddingsComponentApart(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeKobold}, map[string]string{"mixed": koboldMixedSeparateConfig}, withSeparateOverrides(t, "mixed"))

	node.mustPost(t, "/v1/chat/completions", `{"model":"mixed","messages":[]}`)
	node.mustPost(t, "/v1/embeddings", `{"model":"mixed","input":"x"}`)

	built := node.factory.builtFor("mixed")
	if want := []SeparatePoolLane{SeparatePoolWholeConfig, SeparatePoolEmbeddingsComponent}; !slices.Equal(builtLanes(built), want) {
		t.Fatalf("pool built lanes %v (%v), want %v", builtLanes(built), node.factory.builtNames(), want)
	}
	if built[0].reloads.Load() != 1 || built[1].reloads.Load() != 1 {
		t.Fatalf("each process must load the config once: whole=%d embeddings=%d", built[0].reloads.Load(), built[1].reloads.Load())
	}
	if built[0].served.count("/v1/embeddings") != 0 || built[1].served.count("/v1/embeddings") != 1 {
		t.Fatalf("embeddings reached the whole-config process: whole=%d embeddings=%d", built[0].served.count("/v1/embeddings"), built[1].served.count("/v1/embeddings"))
	}
}

func TestSeparatePoolEntryNamesDoNotCollideForSlugTwins(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeKobold}, map[string]string{
		"twin one": koboldSeparateEmbeddingsConfig,
		"twin-one": koboldSeparateEmbeddingsConfig,
	})

	node.mustPost(t, "/v1/embeddings", `{"model":"twin one","input":"x"}`)
	node.mustPost(t, "/v1/embeddings", `{"model":"twin-one","input":"x"}`)

	built := node.factory.built()
	if len(built) != 2 || built[0].name == built[1].name {
		t.Fatalf("pool entries share a process name (data dir and log): %v", node.factory.builtNames())
	}
	for _, backend := range built {
		if !strings.Contains(backend.name, string(SeparatePoolEmbeddingsComponent)) {
			t.Fatalf("entry name %q does not name its pool lane", backend.name)
		}
	}
}

func TestLlamaSeparateOverrideRejectsImageLane(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeLlamaSDCPP}, map[string]string{
		"painter": `{"backend_mode":"llama_sdcpp","sdmodel":"C:/models/dream.safetensors"}`,
	}, withSeparateOverrides(t, "painter"))

	recorder := node.post("/v1/images/generations", `{"model":"painter-dream","prompt":"cat"}`)

	if recorder.Code == http.StatusOK || !strings.Contains(recorder.Body.String(), "separate_runtime_unsupported_lane") {
		t.Fatalf("status=%d body=%s, want the unsupported-lane error", recorder.Code, recorder.Body.String())
	}
	if built := node.factory.built(); len(built) != 0 {
		t.Fatalf("a separate llama process was built for an image config: %v", node.factory.builtNames())
	}
}

func TestSeparateRuntimeSettingsRejectLlamaImageConfig(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeLlamaSDCPP}, map[string]string{
		"painter": `{"backend_mode":"llama_sdcpp","sdmodel":"C:/models/dream.safetensors"}`,
	}, withSeparateOverrides(t))

	recorder := node.post("/router/v1/site/separate-runtimes", `{"local_id":"painter","settings":{"run_separate":true,"triggers":["none"]}}`)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "invalid_request_error") {
		t.Fatalf("status=%d body=%s, want 400 invalid_request_error", recorder.Code, recorder.Body.String())
	}
}

func TestRuntimeStateMarksWholeConfigPoolEntryLoaded(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeKobold}, map[string]string{"talker": koboldChatConfig}, withSeparateOverrides(t, "talker"))
	node.mustPost(t, "/v1/chat/completions", `{"model":"talker","messages":[]}`)
	if len(node.factory.builtFor("talker")) != 1 {
		t.Fatalf("talker did not load into the pool: %v", node.factory.builtNames())
	}

	models := node.service.modelsWithRuntimeState(context.Background(), []cluster.Model{{NodeID: node.service.nodeID, LocalID: "talker", Filename: "talker.kcpps"}})

	if !models[0].Loaded {
		t.Fatal("a whole-config pool entry holding the config is not reported as loaded")
	}
}
