package cook

import (
	"slices"
	"testing"

	"tensors-router/internal/backendmode"
	"tensors-router/internal/catalog"
)

func TestCookOffersRouterRunSeparateForAllBackends(t *testing.T) {
	definition, ok := OptionDefinitionForKey(catalog.RunSeparateKey)
	if !ok {
		t.Fatalf("option %s is not in the cook catalog", catalog.RunSeparateKey)
	}
	for _, mode := range []string{backendmode.Kobold, backendmode.LlamaSDCPP, backendmode.VLLM} {
		if !slices.Contains(definition.Backends, mode) {
			t.Fatalf("option %s is not offered for %s: %v", catalog.RunSeparateKey, mode, definition.Backends)
		}
	}
	if definition.ValueType != ValueBool || definition.Lane != LaneRuntime || definition.Section != SectionRuntime || definition.Default != "false" || definition.Legacy {
		t.Fatalf("unexpected %s definition %#v", catalog.RunSeparateKey, definition)
	}
}

func TestCookMarksRunEmbedSeparateLegacy(t *testing.T) {
	definition, ok := OptionDefinitionForKey(catalog.LegacyRunEmbedSeparateKey)
	if !ok || !definition.Legacy {
		t.Fatalf("option %s must stay listed as legacy, got ok=%t %#v", catalog.LegacyRunEmbedSeparateKey, ok, definition)
	}
}
