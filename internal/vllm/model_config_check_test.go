package vllm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSnapshotFiles(t *testing.T, names ...string) string {
	t.Helper()
	directory := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func writeModelConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chat.kcpps")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func snapshotModelConfig(snapshotPath string, extraFields string) string {
	return `{"backend_mode":"vllm","vllm":{"snapshot":{"path":"` + filepath.ToSlash(snapshotPath) + `","tree_digest":"` + strings.Repeat("a", 64) + `"}` + extraFields + `}}`
}

func TestCheckModelConfigAcceptsSnapshotsInHuggingFaceFormat(t *testing.T) {
	for _, files := range [][]string{
		{"config.json", "model.safetensors"},
		{"config.json", "pytorch_model.bin"},
		{"config.json", "model.safetensors", "model-q4.gguf"},
	} {
		path := writeModelConfig(t, snapshotModelConfig(writeSnapshotFiles(t, files...), ""))
		if err := CheckModelConfig(path, ModelPolicy{}); err != nil {
			t.Errorf("snapshot with %v was refused: %v", files, err)
		}
	}
}

func TestCheckModelConfigNamesTheFileAndTheWayOut(t *testing.T) {
	ggufOnlySnapshot := writeSnapshotFiles(t, "config.json", "Tiny-Q4_K_M.GGUF")
	tests := []struct {
		name    string
		content string
		wants   []string
	}{
		{"GGUF in model_param", `{"backend_mode":"vllm","model_param":"D:\\models\\tiny-q4.gguf"}`, []string{"vllm section is missing", `"tiny-q4.gguf"`, "llama_sdcpp or kobold"}},
		{"GGUF in a model list with vLLM as the global backend", `{"model":["/models/tiny-q4.gguf"]}`, []string{"vllm section is missing", `"tiny-q4.gguf"`, "llama_sdcpp or kobold"}},
		{"null section", `{"backend_mode":"vllm","vllm":null,"model_param":"/models/tiny-q4.gguf"}`, []string{"vllm section is missing", `"tiny-q4.gguf"`}},
		{"no model at all", `{"backend_mode":"vllm"}`, []string{"vllm section is missing", "Hugging Face snapshot", "another backend_mode"}},
		{"snapshot folder with GGUF weights only", snapshotModelConfig(ggufOnlySnapshot, ""), []string{`"Tiny-Q4_K_M.GGUF"`, "snapshot of the original model", "llama_sdcpp or kobold"}},
		{"snapshot path is a GGUF file", snapshotModelConfig(filepath.Join(ggufOnlySnapshot, "Tiny-Q4_K_M.GGUF"), ""), []string{`"Tiny-Q4_K_M.GGUF"`, "cannot load"}},
		{"snapshot folder is missing", snapshotModelConfig(filepath.Join(ggufOnlySnapshot, "absent"), ""), []string{"vllm.snapshot.path", "absent"}},
		{"router-owned option", snapshotModelConfig(ggufOnlySnapshot, `,"serve_args":["--tokenizer=other/model"]`), []string{"--tokenizer", "router-owned"}},
		{"remote code without permission", snapshotModelConfig(ggufOnlySnapshot, `,"trust_remote_code":true`), []string{"trust_remote_code requires explicit administrator configuration"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := CheckModelConfig(writeModelConfig(t, test.content), ModelPolicy{})
			if err == nil {
				t.Fatal("the config was accepted")
			}
			for _, want := range append(test.wants, `model config "chat.kcpps" cannot run on vLLM`) {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error does not contain %q: %v", want, err)
				}
			}
		})
	}
}
