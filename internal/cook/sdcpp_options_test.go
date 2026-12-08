package cook

import (
	"slices"
	"strconv"
	"testing"
)

func TestSDServerRemovedOptionsAreLegacyWithoutNativeFlag(t *testing.T) {
	for _, key := range []string{"sdipadapter", "sdmotionmodule", "sdpulidweights", "sdpulididembedding", "sdpulididweight", "high_noise_sampling_method", "sdimagepreprocess"} {
		definition, ok := OptionDefinitionForKey(key)
		if !ok {
			t.Fatalf("missing option %q", key)
		}
		if !definition.Legacy || definition.NativeFlag != "" || !slices.Equal(definition.Backends, []string{"llama_sdcpp"}) {
			t.Errorf("option %q legacy=%t flag=%q backends=%v, want a legacy llama_sdcpp row with no sd-server flag", key, definition.Legacy, definition.NativeFlag, definition.Backends)
		}
	}
}

func TestOptionsSDServerDroppedStayKoboldOnly(t *testing.T) {
	for _, key := range []string{"sdphotomaker", "sdupscaler"} {
		definition, ok := OptionDefinitionForKey(key)
		if !ok {
			t.Fatalf("missing option %q", key)
		}
		if definition.NativeFlag != "" || !slices.Equal(definition.Backends, []string{"kobold"}) {
			t.Errorf("option %q flag=%q backends=%v, want KoboldCpp only with no sd-server flag", key, definition.NativeFlag, definition.Backends)
		}
	}
}

func TestPredictionChoicesMatchSDServer(t *testing.T) {
	definition, _ := OptionDefinitionForKey("prediction")
	expected := []string{"eps", "v", "edm_v", "flow", "flux_flow", "sefi_flow", "minit2i_flow", "sensenova_u1_flow", "flux3_flow", "h3_av_flow", "ming_image_flow"}
	if !slices.Equal(definition.Choices, expected) {
		t.Fatalf("prediction choices = %v, want sd-server master-1203 values %v", definition.Choices, expected)
	}
}

func TestSDCPPMemoryBudgetChoicesAreGiB(t *testing.T) {
	for _, key := range []string{"sdmaxvram", "sdmaxram"} {
		definition, ok := OptionDefinitionForKey(key)
		if !ok {
			t.Fatalf("missing option %q", key)
		}
		for _, choice := range definition.Choices {
			if amount, err := strconv.ParseFloat(choice, 64); err == nil && amount >= 1024 {
				t.Errorf("option %q offers %s, but sd-server reads the budget in GiB", key, choice)
			}
		}
	}
}
