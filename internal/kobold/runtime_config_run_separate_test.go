package kobold

import (
	"os"
	"path/filepath"
	"testing"
)

const routerRunSeparateMixedConfig = `{
	"model_param":"C:/models/text.gguf",
	"embeddingsmodel":"C:/models/embed.gguf",
	"embeddingsmaxctx":2048,
	"router_run_separate":true
}`

func writeRunSeparateConfig(t *testing.T, content string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	filename := "separate.kcpps"
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, filename
}

func TestKoboldEmbeddingsRoleAcceptsRouterRunSeparate(t *testing.T) {
	dir, filename := writeRunSeparateConfig(t, routerRunSeparateMixedConfig)
	embeddings, err := NewEmbeddingsManager(ProcessConfig{BackendURL: "http://127.0.0.1:5004", ConfigDir: dir, Multiuser: 1})
	if err != nil {
		t.Fatal(err)
	}

	_, embeddingsPath, _, err := embeddings.runtimeConfig(filename)
	if err != nil {
		t.Fatalf("embeddings role must run a config that sets only router_run_separate: %v", err)
	}

	values := readRuntimeConfigValues(t, embeddingsPath)
	if string(values["embeddingsmodel"]) != `"C:/models/embed.gguf"` {
		t.Fatalf("embeddings runtime config lost its model %#v", values)
	}
	if _, present := values["model_param"]; present {
		t.Fatalf("embeddings runtime config retained the text model %#v", values)
	}
}

func TestKoboldPrimaryRoleStripsEmbeddingKeysForRouterRunSeparate(t *testing.T) {
	dir, filename := writeRunSeparateConfig(t, routerRunSeparateMixedConfig)
	primary, err := NewManager(ProcessConfig{BackendURL: "http://127.0.0.1:5001", ConfigDir: dir, Multiuser: 1})
	if err != nil {
		t.Fatal(err)
	}

	_, primaryPath, _, err := primary.runtimeConfig(filename)
	if err != nil {
		t.Fatal(err)
	}
	if primaryPath == "" {
		t.Fatal("primary role launched the source config, so KoboldCpp would load the separate embeddings model too")
	}

	values := readRuntimeConfigValues(t, primaryPath)
	for _, stripped := range []string{"embeddingsmodel", "embeddingsmaxctx", "router_run_separate"} {
		if _, present := values[stripped]; present {
			t.Fatalf("primary runtime config retained %s %#v", stripped, values)
		}
	}
	if string(values["model_param"]) != `"C:/models/text.gguf"` {
		t.Fatalf("primary runtime config lost the text model %#v", values)
	}
}

func TestKoboldPrimaryRoleStripsMixedCaseEmbeddingKeys(t *testing.T) {
	dir, filename := writeRunSeparateConfig(t, `{
		"model_param":"C:/models/text.gguf",
		"EmbeddingsModel":"C:/models/embed.gguf",
		"RUN_EMBED_SEPARATE":true
	}`)
	primary, err := NewManager(ProcessConfig{BackendURL: "http://127.0.0.1:5001", ConfigDir: dir, Multiuser: 1})
	if err != nil {
		t.Fatal(err)
	}

	_, primaryPath, _, err := primary.runtimeConfig(filename)
	if err != nil {
		t.Fatal(err)
	}
	if primaryPath == "" {
		t.Fatal("primary role launched the source config although the catalog treats it as separate")
	}

	values := readRuntimeConfigValues(t, primaryPath)
	for _, stripped := range []string{"EmbeddingsModel", "RUN_EMBED_SEPARATE"} {
		if _, present := values[stripped]; present {
			t.Fatalf("primary runtime config retained %s %#v", stripped, values)
		}
	}
}
