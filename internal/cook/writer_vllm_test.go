package cook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/backendmode"
	"tensors-router/internal/catalog"
)

func TestWriterRefusesAVLLMConfigThatCannotLoad(t *testing.T) {
	validSection := `{"snapshot":{"path":"/models/m","tree_digest":"` + strings.Repeat("a", 64) + `"}}`
	cases := []struct {
		name        string
		source      string
		defaultMode string
		options     Options
		reason      string
	}{
		{"switched without a section", `{"backend_mode":"kobold","model_param":"/models/q4.gguf"}`, backendmode.Kobold, Options{"backend_mode": json.RawMessage(`"vllm"`)}, "q4.gguf"},
		{"global vLLM without a section", `{"contextsize":4096}`, backendmode.VLLM, Options{"contextsize": json.RawMessage(`8192`)}, "the vllm section is missing"},
		{"MCP kept from the source", `{"backend_mode":"kobold","mcp_enabled":true}`, backendmode.Kobold, Options{"backend_mode": json.RawMessage(`"vllm"`), "vllm": json.RawMessage(validSection)}, "vLLM does not support MCP"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "source.kcpps"), []byte(testCase.source), 0o600); err != nil {
				t.Fatal(err)
			}
			writer := Writer{ConfigDir: dir, Catalog: catalog.New(dir), DefaultBackendMode: testCase.defaultMode}

			_, err := writer.Apply(NodeConfigRequest{ID: "cooked", Components: []Component{{Kind: KindText, ModelID: "source"}}, Options: testCase.options})

			if err == nil || !strings.Contains(err.Error(), testCase.reason) {
				t.Errorf("error = %v, want the reason %q", err, testCase.reason)
			}
			if _, err := os.Stat(filepath.Join(dir, "cooked.kcpps")); !os.IsNotExist(err) {
				t.Errorf("a refused config was written: %v", err)
			}
		})
	}
}
