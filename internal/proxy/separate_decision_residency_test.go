package proxy

import (
	"slices"
	"testing"
)

func TestLlamaDecisionConfigWithRunSeparateIsResident(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeLlamaSDCPP}, map[string]string{
		"resident": residentDecisionConfig,
		"chatone":  llamaChatOneConfig,
		"chattwo":  llamaChatTwoConfig,
	})

	node.mustPost(t, pathSystemOne, `{"model":"resident","questions":{}}`)
	node.mustPost(t, "/v1/chat/completions", `{"model":"chatone","messages":[]}`)
	node.mustPost(t, "/v1/chat/completions", `{"model":"chattwo","messages":[]}`)
	node.mustPost(t, pathSystemOne, `{"model":"resident","questions":{}}`)

	resident := node.factory.onlyBuiltFor("resident")
	if resident.lane != SeparatePoolWholeConfig || resident.reloads.Load() != 1 || resident.unloads.Load() != 0 || resident.stops.Load() != 0 {
		t.Fatalf("resident decision process lane=%s reloads=%d unloads=%d stops=%d, want whole_config loaded once and never evicted",
			resident.lane, resident.reloads.Load(), resident.unloads.Load(), resident.stops.Load())
	}
	if served := resident.served.count(pathSystemOne); served != 2 {
		t.Fatalf("resident process served %d systemone requests, want 2", served)
	}
	if shared := node.shared[BackendModeLlamaSDCPP]; shared.served.count(pathSystemOne) != 0 || shared.reloads.Load() != 2 {
		t.Fatalf("shared runtime systemone=%d reloads=%d, want only the two chat configs", shared.served.count(pathSystemOne), shared.reloads.Load())
	}
}

func TestGraniteSwitchChatFollowsResidentProcess(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeLlamaSDCPP}, map[string]string{"granite": residentGraniteConfig})

	node.mustPost(t, "/v1/chat/completions", `{"model":"granite","messages":[]}`)

	if built := node.factory.builtFor("granite"); len(built) != 1 || built[0].served.count("/v1/chat/completions") != 1 {
		t.Fatalf("granite-switch chat did not reach its resident process: %v", node.factory.builtNames())
	}
	if shared := node.shared[BackendModeLlamaSDCPP]; shared.served.count("/v1/chat/completions") != 0 || shared.reloads.Load() != 0 {
		t.Fatalf("granite-switch chat used the shared runtime: chat=%d reloads=%d", shared.served.count("/v1/chat/completions"), shared.reloads.Load())
	}
}

func TestExplicitLoadOfResidentDecisionConfigUsesPool(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeLlamaSDCPP}, map[string]string{"resident": residentDecisionConfig})

	postRouterLoad(t, node.service, `{"model":"resident"}`)

	if built := node.factory.builtFor("resident"); len(built) != 1 || built[0].reloads.Load() != 1 {
		t.Fatalf("explicit load did not create the resident entry: %v", node.factory.builtNames())
	}
	if shared := node.shared[BackendModeLlamaSDCPP]; shared.reloads.Load() != 0 {
		t.Fatalf("explicit load used the shared runtime: reloads=%d", shared.reloads.Load())
	}
}

func TestDecisionConfigWithEmbeddingsRunsTwoResidentEntries(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeLlamaSDCPP}, map[string]string{
		"mixed": `{"backend_mode":"llama_sdcpp","model_param":"clef.gguf","decision_type":"clef","embeddingsmodel":"embed.gguf","router_run_separate":true}`,
	})

	node.mustPost(t, pathSystemOne, `{"model":"mixed","questions":{}}`)
	node.mustPost(t, "/v1/embeddings", `{"model":"mixed","input":"x"}`)

	built := node.factory.builtFor("mixed")
	if want := []SeparatePoolLane{SeparatePoolWholeConfig, SeparatePoolEmbeddingsComponent}; !slices.Equal(builtLanes(built), want) {
		t.Fatalf("pool built %v, want lanes %v", node.factory.builtNames(), want)
	}
	if shared := node.shared[BackendModeLlamaSDCPP]; shared.reloads.Load() != 0 {
		t.Fatalf("a resident capability loaded on the shared runtime: reloads=%d", shared.reloads.Load())
	}
}

func TestKoboldDecisionRunSeparateIsIgnored(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeKobold}, map[string]string{
		"granite": `{"backend_mode":"kobold","model_param":"C:/models/granite.gguf","decision_type":"granite-switch","router_run_separate":true}`,
	})

	node.mustPost(t, "/v1/chat/completions", `{"model":"granite","messages":[]}`)

	if built := node.factory.built(); len(built) != 0 {
		t.Fatalf("kobold decision config was pooled: %v", node.factory.builtNames())
	}
	if shared := node.shared[BackendModeKobold]; shared.reloads.Load() != 1 {
		t.Fatalf("kobold decision config did not load on the shared runtime: reloads=%d", shared.reloads.Load())
	}
}
