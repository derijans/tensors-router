package native

import (
	"os"
	"path/filepath"
	"testing"

	"tensors-router/internal/catalog"
)

func loadRouterRunSeparateConfig(t *testing.T) catalog.RuntimeConfig {
	t.Helper()
	path := filepath.Join(t.TempDir(), "separate.kcpps")
	content := `{
		"model_param":"C:/models/text.gguf",
		"embeddingsmodel":"C:/models/embed.gguf",
		"router_run_separate":true
	}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	metadata, err := catalog.LoadRuntimeConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	return metadata
}

func TestLlamaArgumentsOmitEmbeddingsFlagForRouterRunSeparate(t *testing.T) {
	args, err := llamaArguments(loadRouterRunSeparateConfig(t), launchTarget{})
	if err != nil {
		t.Fatal(err)
	}

	if containsArgument(args, "--embeddings") {
		t.Fatalf("primary llama-server must leave embeddings to the separate runtime, got %#v", args)
	}
	if !containsAdjacentArguments(args, "--model", "C:/models/text.gguf") {
		t.Fatalf("primary llama-server must load the text model, got %#v", args)
	}
}

func TestLlamaEmbeddingArgumentsAcceptRouterRunSeparate(t *testing.T) {
	args, err := llamaEmbeddingArguments(loadRouterRunSeparateConfig(t), launchTarget{})
	if err != nil {
		t.Fatalf("embeddings runtime must run a config that sets only router_run_separate: %v", err)
	}

	if !containsAdjacentArguments(args, "--model", "C:/models/embed.gguf") || !containsArgument(args, "--embeddings") {
		t.Fatalf("embeddings runtime must serve the embeddings model, got %#v", args)
	}
}
