package cook

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/catalog"
)

const legacySeparateEmbeddingConfig = `{
	"embeddingsmodel":"embed.gguf",
	"embeddingsmaxctx":2048,
	"run_embed_separate":true
}`

func TestWriterApplyMigratesLegacyRunEmbedSeparate(t *testing.T) {
	dir := packageTempDir(t)
	root := packageTempDir(t)
	embedPath := filepath.Join(root, "embed.gguf")
	writeTestFile(t, embedPath, "embed")
	writeTestFile(t, filepath.Join(dir, "embed.kcpps"), legacySeparateEmbeddingConfig)
	writeTestFile(t, filepath.Join(dir, "shouting.kcpps"), `{"embeddingsmodel":"embed.gguf","RUN_EMBED_SEPARATE":true,"Router_Run_Separate":false}`)
	writer := Writer{ConfigDir: dir, FileRoots: []string{root}, Catalog: catalog.New(dir), NodeID: "node-a"}

	requests := map[string]NodeConfigRequest{
		"from-mixed-case-keys": {
			ID:         "from-mixed-case-keys",
			Components: []Component{{Kind: KindEmbeddings, Source: SourceConfig, ModelID: "shouting"}},
			Options:    Options{"embeddingsmaxctx": json.RawMessage("1024")},
		},
		"from-source-config": {
			ID:         "from-source-config",
			Components: []Component{{Kind: KindEmbeddings, Source: SourceConfig, ModelID: "embed"}},
			Options:    Options{"embeddingsmaxctx": json.RawMessage("1024")},
		},
		"from-request-option": {
			ID:         "from-request-option",
			Components: []Component{{Kind: KindEmbeddings, Source: SourceFile, FilePath: embedPath}},
			Options:    Options{catalog.LegacyRunEmbedSeparateKey: json.RawMessage("true")},
		},
	}
	for name, request := range requests {
		if _, err := writer.Apply(request); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		saved := readSavedConfig(t, filepath.Join(dir, name+configExtension))
		if string(saved[catalog.RunSeparateKey]) != "true" {
			t.Fatalf("%s: saved %s=%s, want true", name, catalog.RunSeparateKey, saved[catalog.RunSeparateKey])
		}
		for key, value := range saved {
			if strings.EqualFold(key, catalog.LegacyRunEmbedSeparateKey) || (strings.EqualFold(key, catalog.RunSeparateKey) && key != catalog.RunSeparateKey) {
				t.Fatalf("%s: stale key kept on save: %s=%s", name, key, value)
			}
		}
	}
}

func TestWriterApplyDropsDisabledLegacyRunEmbedSeparate(t *testing.T) {
	dir := packageTempDir(t)
	writeTestFile(t, filepath.Join(dir, "embed.kcpps"), legacySeparateEmbeddingConfig)
	writer := Writer{ConfigDir: dir, Catalog: catalog.New(dir), NodeID: "node-a"}

	_, err := writer.Apply(NodeConfigRequest{
		ID:         "shared",
		Components: []Component{{Kind: KindEmbeddings, Source: SourceConfig, ModelID: "embed"}},
		Options:    Options{catalog.LegacyRunEmbedSeparateKey: json.RawMessage("false")},
	})
	if err != nil {
		t.Fatal(err)
	}
	saved := readSavedConfig(t, filepath.Join(dir, "shared"+configExtension))
	for _, key := range []string{catalog.RunSeparateKey, catalog.LegacyRunEmbedSeparateKey} {
		if value, present := saved[key]; present {
			t.Fatalf("disabled legacy key saved as %s=%s", key, value)
		}
	}
}

func TestWriterDryRunWritesNoFile(t *testing.T) {
	dir := packageTempDir(t)
	writeTestFile(t, filepath.Join(dir, "embed.kcpps"), legacySeparateEmbeddingConfig)
	writer := Writer{ConfigDir: dir, Catalog: catalog.New(dir), NodeID: "node-a"}

	_, err := writer.Preview(NodeConfigRequest{
		ID:         "previewed",
		Components: []Component{{Kind: KindEmbeddings, Source: SourceConfig, ModelID: "embed"}},
		Options:    Options{"embeddingsmaxctx": json.RawMessage("1024")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "previewed"+configExtension)); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote a config file: %v", err)
	}
}

func TestReusedConfigIsNotRewritten(t *testing.T) {
	dir := packageTempDir(t)
	source := filepath.Join(dir, "embed.kcpps")
	writeTestFile(t, source, legacySeparateEmbeddingConfig)
	writer := Writer{ConfigDir: dir, Catalog: catalog.New(dir), NodeID: "node-a"}

	result, err := writer.Apply(NodeConfigRequest{
		ID:         "embed",
		Overwrite:  true,
		Components: []Component{{Kind: KindEmbeddings, Source: SourceConfig, ModelID: "embed"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Reused {
		t.Fatalf("expected the source config to be reused, got %#v", result)
	}
	content, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content, []byte(legacySeparateEmbeddingConfig)) {
		t.Fatalf("reused config was rewritten:\n%s", content)
	}
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readSavedConfig(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]json.RawMessage
	if err := json.Unmarshal(content, &saved); err != nil {
		t.Fatal(err)
	}
	return saved
}
