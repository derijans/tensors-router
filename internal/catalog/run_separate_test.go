package catalog

import (
	"path/filepath"
	"testing"
)

const (
	separateEmbeddingsConfig = `{"backend_mode":"llama_sdcpp","nomodel":true,"model":[],"embeddingsmodel":"/models/embed.gguf"`
	decisionLaunchConfig     = `{"model_param":"/models/decision.gguf","contextsize":4096`
	vllmGenerationDecision   = "Qwen3_5ForConditionalGeneration"
	vllmPoolingDecision      = "Qwen3_5Model"
	vllmGenerationRejection  = "router_run_separate is not supported for vLLM decision models on the generation runner; only pooling-runner decision models run separately"
)

func TestRouterRunSeparateMarksEmbeddingsSeparate(t *testing.T) {
	dir := t.TempDir()
	writeCatalogFile(t, dir, "embed.kcpps", separateEmbeddingsConfig+`,"router_run_separate":true}`)

	metadata, err := LoadRuntimeConfig(filepath.Join(dir, "embed.kcpps"))
	if err != nil {
		t.Fatal(err)
	}
	if path := metadata.TextModelPath(); path != "" {
		t.Fatalf("TextModelPath() = %q, want no primary text model for a separately run embeddings model", path)
	}
	models, err := New(dir).List()
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].Capabilities.Embeddings == nil || !models[0].Capabilities.Embeddings.Separate {
		t.Fatalf("router_run_separate did not mark the embeddings capability separate: %#v", models)
	}
}

func TestRunSeparateAliasTable(t *testing.T) {
	rows := []struct {
		name       string
		keys       string
		separate   bool
		usesLegacy bool
	}{
		{name: "legacy only", keys: `,"run_embed_separate":true`, separate: true, usesLegacy: true},
		{name: "new only", keys: `,"router_run_separate":true`, separate: true},
		{name: "both", keys: `,"run_embed_separate":true,"router_run_separate":true`, separate: true, usesLegacy: true},
		{name: "neither"},
		{name: "both explicitly false", keys: `,"run_embed_separate":false,"router_run_separate":false`},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			metadata, err := DecodeRuntimeConfig([]byte(separateEmbeddingsConfig + row.keys + `}`))
			if err != nil {
				t.Fatal(err)
			}
			if metadata.RunsSeparate() != row.separate || metadata.UsesLegacyRunEmbedSeparate() != row.usesLegacy {
				t.Fatalf("RunsSeparate()=%v UsesLegacyRunEmbedSeparate()=%v, want %v %v", metadata.RunsSeparate(), metadata.UsesLegacyRunEmbedSeparate(), row.separate, row.usesLegacy)
			}
			capabilities := capabilitiesFromMetadata(metadata, false, false, true, false, false, false)
			if capabilities.Embeddings == nil || capabilities.Embeddings.Separate != row.separate {
				t.Fatalf("derived embeddings capability = %#v, want Separate=%v", capabilities.Embeddings, row.separate)
			}
		})
	}
}

func TestRunSeparateKeyChangesLaunchFingerprint(t *testing.T) {
	requireSharedRuntime(t, decisionLaunchConfig+`}`, decisionLaunchConfig+`,"router_run_separate":true}`, sharingPolicy, false)
}

func TestLegacyAndNewRunSeparateShareLaunchFingerprint(t *testing.T) {
	legacy := decisionLaunchConfig + `,"embeddingsmodel":"/models/embed.gguf","run_embed_separate":true}`
	migrated := decisionLaunchConfig + `,"embeddingsmodel":"/models/embed.gguf","router_run_separate":true}`

	requireSharedRuntime(t, legacy, migrated, sharingPolicy, true)
}

func TestVLLMGenerationDecisionRejectsRunSeparate(t *testing.T) {
	for _, key := range []string{RunSeparateKey, LegacyRunEmbedSeparateKey} {
		t.Run(key, func(t *testing.T) {
			model := newVLLMDecisionFixture(t, vllmGenerationDecision, nil, map[string]any{key: true}).model()
			if model.AssetState != "failed" || model.AssetFailure != vllmGenerationRejection {
				t.Fatalf("state=%q failure=%q, want failed with %q", model.AssetState, model.AssetFailure, vllmGenerationRejection)
			}
		})
	}
}

func TestVLLMPoolingDecisionAcceptsRunSeparate(t *testing.T) {
	fixture := newVLLMDecisionFixture(t, vllmPoolingDecision, map[string]any{"runner": "pooling"}, map[string]any{RunSeparateKey: true})
	fixture.writeSnapshotFile("decision_config.json", `{}`)
	model := fixture.model()
	if model.AssetState == "failed" || model.Capabilities.Decisions == nil {
		t.Fatalf("state=%q failure=%q decisions=%#v, want a served pooling decision model", model.AssetState, model.AssetFailure, model.Capabilities.Decisions)
	}
}
