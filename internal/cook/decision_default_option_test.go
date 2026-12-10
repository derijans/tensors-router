package cook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"tensors-router/internal/backendmode"
	"tensors-router/internal/catalog"
)

func TestCookOffersDecisionDefaultForLlamaAndVLLMOnly(t *testing.T) {
	definition, ok := OptionDefinitionForKey(catalog.DecisionDefaultKey)
	if !ok {
		t.Fatalf("option %s is not in the cook catalog", catalog.DecisionDefaultKey)
	}
	if !slices.Equal(definition.Backends, []string{backendmode.LlamaSDCPP, backendmode.VLLM}) {
		t.Fatalf("option %s backends=%v, want llama_sdcpp and vllm without kobold", catalog.DecisionDefaultKey, definition.Backends)
	}
	if definition.ValueType != ValueBool || definition.Lane != LaneText || definition.Default != "false" || definition.NativeFlag != "" || !slices.Equal(definition.Choices, boolChoices()) {
		t.Fatalf("unexpected %s definition %#v", catalog.DecisionDefaultKey, definition)
	}
}

func TestWriterKeepsDecisionDefaultMarkerOnRewrite(t *testing.T) {
	dir := packageTempDir(t)
	if err := os.WriteFile(filepath.Join(dir, "d1.kcpps"), []byte(`{
		"backend_mode":"llama_sdcpp",
		"model_param":"d1.gguf",
		"router_decision_default":true
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	writer := Writer{ConfigDir: dir, Catalog: catalog.New(dir), NodeID: "node-a"}
	if _, err := writer.Apply(NodeConfigRequest{
		ID:         "d1-long",
		Components: []Component{{Kind: KindText, Source: SourceConfig, ModelID: "d1"}},
		Options:    Options{"contextsize": json.RawMessage(`8192`)},
	}); err != nil {
		t.Fatal(err)
	}
	body := readConfigBody(t, filepath.Join(dir, "d1-long.kcpps"))
	if body[catalog.DecisionDefaultKey] != true {
		t.Fatalf("rewritten config lost %s: %#v", catalog.DecisionDefaultKey, body)
	}
}
