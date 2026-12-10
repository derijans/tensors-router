package proxy

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/modelstate"
	"tensors-router/internal/unloadpolicy"
)

func placementOverrideStore(t *testing.T, overrides map[string]modelstate.SeparateRuntimeSettings) separateLaneOption {
	t.Helper()
	store, err := modelstate.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for modelID, settings := range overrides {
		if err := store.SetSeparateRuntime(context.Background(), modelID, settings); err != nil {
			t.Fatal(err)
		}
	}
	return func(settings *separateLaneSettings) { settings.store = store }
}

func placementFor(t *testing.T, node separateLaneNode, modelID string, readiness backendReadiness) (separatePlacement, error) {
	t.Helper()
	model, ok := node.service.catalogModelForFilename(modelID + ".kcpps")
	if !ok {
		t.Fatalf("model %q missing from catalog", modelID)
	}
	metadata, err := catalog.LoadRuntimeConfig(filepath.Join(node.service.configDir, model.Filename))
	if err != nil {
		t.Fatal(err)
	}
	mode, err := node.service.catalogModelBackendMode(model)
	if err != nil {
		t.Fatal(err)
	}
	return node.service.separatePlacementFor(context.Background(), mode, readiness, metadata, model)
}

func TestSeparatePlacementRules(t *testing.T) {
	llamaImage := `{"backend_mode":"llama_sdcpp","sdmodel":"C:/models/dream.safetensors"}`
	node := newSeparateLaneNode(t, []string{BackendModeKobold, BackendModeLlamaSDCPP}, map[string]string{
		"legacyembed":   koboldSeparateEmbeddingsConfig,
		"newembed":      `{"backend_mode":"llama_sdcpp","nomodel":true,"model":[],"embeddingsmodel":"e.gguf","router_run_separate":true}`,
		"plainseparate": `{"backend_mode":"llama_sdcpp","model_param":"x.gguf","router_run_separate":true}`,
		"resident":      residentDecisionConfig,
		"koboldgranite": `{"backend_mode":"kobold","model_param":"C:/models/granite.gguf","decision_type":"granite-switch","router_run_separate":true}`,
		"optedout":      residentDecisionConfig,
		"koboldpainter": `{"backend_mode":"kobold","sdmodel":"C:/models/dream.safetensors"}`,
		"llamapainter":  llamaImage,
		"triggered":     koboldChatConfig,
	}, placementOverrideStore(t, map[string]modelstate.SeparateRuntimeSettings{
		"optedout":      {RunSeparate: false, UnloadTriggers: []string{"none"}},
		"koboldpainter": {RunSeparate: true, UnloadTriggers: []string{"none"}},
		"llamapainter":  {RunSeparate: true, UnloadTriggers: []string{"none"}},
		"triggered":     {RunSeparate: true, UnloadTriggers: []string{"family:llama_sdcpp"}},
	}))

	for _, test := range []struct {
		modelID   string
		readiness backendReadiness
		separate  bool
		lane      SeparatePoolLane
	}{
		{"legacyembed", readinessEmbeddings, true, SeparatePoolEmbeddingsComponent},
		{"newembed", readinessEmbeddings, true, SeparatePoolEmbeddingsComponent},
		{"plainseparate", readinessText, false, ""},
		{"resident", readinessText, true, SeparatePoolWholeConfig},
		{"koboldgranite", readinessText, false, ""},
		{"optedout", readinessText, false, ""},
		{"koboldpainter", readinessImage, true, SeparatePoolWholeConfig},
		{"triggered", readinessText, true, SeparatePoolWholeConfig},
	} {
		placement, err := placementFor(t, node, test.modelID, test.readiness)
		if err != nil {
			t.Fatalf("%s: %v", test.modelID, err)
		}
		if placement.runSeparate != test.separate || test.separate && placement.poolLane != test.lane {
			t.Fatalf("%s: placement %+v, want separate=%t lane=%s", test.modelID, placement, test.separate, test.lane)
		}
	}

	if placement, _ := placementFor(t, node, "triggered", readinessText); !slices.Equal(placement.triggers, unloadpolicy.Selection{"family:llama_sdcpp"}) {
		t.Fatalf("override triggers %v not used", placement.triggers)
	}
	for _, readiness := range []backendReadiness{readinessImage, readinessSpeech, readinessTranscription, readinessMusic} {
		if _, err := placementFor(t, node, "llamapainter", readiness); !errors.Is(err, errSeparateRuntimeUnsupportedLane) {
			t.Fatalf("llama readiness %d: err=%v, want errSeparateRuntimeUnsupportedLane", readiness, err)
		}
	}
}
