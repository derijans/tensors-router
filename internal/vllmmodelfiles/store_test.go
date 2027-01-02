package vllmmodelfiles

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/gguf"
	"tensors-router/internal/vllm"
)

func openedStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func draftWith(t *testing.T, store *Store, files map[string]string) *Draft {
	t.Helper()
	draft, err := store.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := draft.Add(name, strings.NewReader(content)); err != nil {
			t.Fatal(err)
		}
	}
	return draft
}

func modelFiles(tokenizer string) map[string]string {
	return map[string]string{"config.json": `{"model_type":"qwen3","num_hidden_layers":2,"hidden_size":8,"vocab_size":16}`, "tokenizer.json": tokenizer}
}

func TestOnlyConfigAndTokenizerFilesAreAccepted(t *testing.T) {
	store := openedStore(t)
	draft := draftWith(t, store, nil)
	for name, content := range map[string]string{
		"modeling_custom.py": "print()", "model.safetensors": "weights", "../config.json": "{}", `..\config.json`: "{}", "sub/config.json": "{}",
		"C:config.json": "{}", ".origin": "{}", "": "{}", "config.json": "not json", "tokenizer_config.json": `{} {}`, "tokenizer.model": "",
	} {
		var refused RefusedFileError
		if err := draft.Add(name, strings.NewReader(content)); !errors.As(err, &refused) {
			t.Errorf("%q with %q: error = %v, want a refusal", name, content, err)
		}
	}
	entries, err := os.ReadDir(draft.Folder())
	if err != nil || len(entries) != 0 {
		t.Fatalf("refused files left %v behind, error %v", entries, err)
	}
	if outside, _ := filepath.Glob(filepath.Join(filepath.Dir(store.Folder()), "*")); len(outside) != 1 {
		t.Fatalf("something was written outside of the folder: %v", outside)
	}
}

func TestFilesOverTheSizeLimitLeaveNothingBehind(t *testing.T) {
	draft := draftWith(t, openedStore(t), nil)
	var refused RefusedFileError
	if err := draft.Add("tokenizer.model", bytes.NewReader(make([]byte, MaximumFileBytes+1))); !errors.As(err, &refused) {
		t.Fatalf("error = %v", err)
	}
	if entries, _ := os.ReadDir(draft.Folder()); len(entries) != 0 {
		t.Fatalf("left behind: %v", entries)
	}
}

func TestEveryModelKeepsItsOwnSet(t *testing.T) {
	store := openedStore(t)
	first, err := draftWith(t, store, modelFiles(`{"model":"first"}`)).Keep()
	if err != nil {
		t.Fatal(err)
	}
	second, err := draftWith(t, store, modelFiles(`{"model":"second"}`)).Keep()
	if err != nil {
		t.Fatal(err)
	}
	again, err := draftWith(t, store, modelFiles(`{"model":"first"}`)).Keep()
	if err != nil {
		t.Fatal(err)
	}

	if first.Path == second.Path || again != first {
		t.Fatalf("first %#v, second %#v, first again %#v", first, second, again)
	}
	for _, kept := range []vllm.SnapshotIdentity{first, second} {
		if err := vllm.VerifySnapshot(kept); err != nil {
			t.Errorf("%s: %v", kept.Path, err)
		}
	}
	if drafts, _ := os.ReadDir(filepath.Join(store.Folder(), draftsName)); len(drafts) != 0 {
		t.Errorf("drafts left behind: %v", drafts)
	}
}

func TestIncompleteSetIsNotKept(t *testing.T) {
	draft := draftWith(t, openedStore(t), map[string]string{"config.json": "{}"})
	if _, err := draft.Keep(); err == nil || !strings.Contains(err.Error(), "tokenizer.json") {
		t.Fatalf("error = %v, want the missing tokenizer", err)
	}
}

func TestOriginIsKeptOnlyWhileTheFilesAreThoseOfTheRepository(t *testing.T) {
	store, origin := openedStore(t), Origin{Repository: "owner/model", Commit: "abc"}
	fetched := draftWith(t, store, modelFiles(`{"model":"fetched"}`))
	if err := fetched.RememberOrigin(origin); err != nil {
		t.Fatal(err)
	}
	kept, err := fetched.Keep()
	if err != nil || kept.Repository != "owner/model" || kept.Revision != "abc" {
		t.Fatalf("kept = %#v, error = %v", kept, err)
	}
	changed := draftWith(t, store, modelFiles(`{"model":"fetched"}`))
	if err := changed.RememberOrigin(origin); err != nil {
		t.Fatal(err)
	}
	if err := changed.Add("tokenizer.json", strings.NewReader(`{"model":"uploaded"}`)); err != nil {
		t.Fatal(err)
	}
	if kept, err := changed.Keep(); err != nil || kept.Repository != "" {
		t.Fatalf("a changed set still claims to come from %q, error %v", kept.Repository, err)
	}
}

func TestOnlyOldDraftsAreRemoved(t *testing.T) {
	store := openedStore(t)
	draft := draftWith(t, store, modelFiles(`{}`))
	if err := store.RemoveExpiredDrafts(time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Draft(draft.ID); err != nil {
		t.Fatalf("a new draft was removed: %v", err)
	}
	if err := store.RemoveExpiredDrafts(time.Now().Add(2 * draftLifetime)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Draft(draft.ID); !errors.Is(err, ErrUnknownDraft) {
		t.Fatalf("error = %v", err)
	}
}

func TestDraftsCannotWriteThroughASymbolicLink(t *testing.T) {
	store := openedStore(t)
	draft := draftWith(t, store, nil)
	outside := filepath.Join(t.TempDir(), "victim.json")
	if err := os.WriteFile(outside, []byte(`{"untouched":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"config.json", "config.json" + partialSuffix} {
		if err := os.Symlink(outside, filepath.Join(draft.Folder(), name)); err != nil {
			t.Skipf("this system does not allow symbolic links: %v", err)
		}
	}

	_ = draft.Add("config.json", strings.NewReader(`{"attack":true}`))

	if content, err := os.ReadFile(outside); err != nil || string(content) != `{"untouched":true}` {
		t.Fatalf("the file outside became %q, error %v", content, err)
	}
}

func TestDraftIDsCannotLeadOutOfTheFolder(t *testing.T) {
	store := openedStore(t)
	for _, id := range []string{"..", "../..", "", ".", strings.Repeat("a", 31), strings.Repeat("g", 32)} {
		if _, err := store.Draft(id); !errors.Is(err, ErrUnknownDraft) {
			t.Errorf("%q: error = %v", id, err)
		}
	}
}

func TestFactsAreReadFromNestedConfigsToo(t *testing.T) {
	facts, err := ParseModelConfig([]byte(`{"architectures":["Gemma3ForConditionalGeneration"],"quantization_config":{"quant_method":"compressed-tensors","format":"pack-quantized"},"text_config":{"num_hidden_layers":48,"hidden_size":3840,"vocab_size":262208,"max_position_embeddings":131072},"vision_config":{"hidden_size":1152}}`))
	if err != nil {
		t.Fatal(err)
	}
	if facts.Layers != 48 || facts.EmbeddingSize != 3840 || facts.ContextLimit != 131072 || !facts.SeesImages || facts.QuantizationMethod != "compressed-tensors" || facts.CompressionFormat != "pack-quantized" {
		t.Fatalf("facts = %#v", facts)
	}
	if facts, err := ParseModelConfig([]byte(`{"quantization":{"bits":4},"quantization_config":null}`)); err != nil || facts.QuantizationMethod != "mlx" {
		t.Fatalf("MLX facts = %#v, error %v", facts, err)
	}
}

func TestFilesOfAnotherModelAreRecognized(t *testing.T) {
	facts := Facts{Layers: 36, EmbeddingSize: 4096, TokenCount: 151936}
	matching := gguf.Metadata{BlockCount: 36, EmbeddingLength: 4096, TokenCount: 151936}
	if difference := facts.DifferenceTo(matching); difference != "" {
		t.Fatalf("matching files were refused: %s", difference)
	}
	for name, other := range map[string]gguf.Metadata{
		"36 layers": {BlockCount: 48, EmbeddingLength: 4096, TokenCount: 151936},
		"4096":      {BlockCount: 36, EmbeddingLength: 2048, TokenCount: 151936},
		"151936":    {BlockCount: 36, EmbeddingLength: 4096, TokenCount: 32000},
	} {
		if difference := facts.DifferenceTo(other); difference == "" {
			t.Errorf("a difference in %s was not noticed", name)
		}
	}
}
