package catalog

import (
	"testing"

	"tensors-router/internal/backendmode"
)

func TestRemovedOptionsForLlamaSDCPP(t *testing.T) {
	rejected := []string{"sdphotomaker", "sdipadapter", "sdmotionmodule", "sdpulidweights", "sdpulididembedding", "sdpulididweight"}
	ignored := []string{"high_noise_sampling_method", "sdimagepreprocess", "sdupscaler"}
	for _, key := range rejected {
		assertRemovedOptionEffect(t, key, RemovedOptionRejected)
	}
	for _, key := range ignored {
		assertRemovedOptionEffect(t, key, RemovedOptionIgnored)
	}
	if got := len(RemovedOptionsFor(backendmode.LlamaSDCPP)); got != len(rejected)+len(ignored) {
		t.Fatalf("llama_sdcpp removed options = %d, want %d", got, len(rejected)+len(ignored))
	}
}

func TestRemovedOptionsDoNotApplyToOtherBackends(t *testing.T) {
	if _, ok := RemovedOptionFor("sdphotomaker", backendmode.Kobold); ok {
		t.Fatal("KoboldCpp keeps PhotoMaker, but sdphotomaker is listed as removed for kobold")
	}
	if options := RemovedOptionsFor(backendmode.Kobold); len(options) != 0 {
		t.Fatalf("kobold has removed options %#v", options)
	}
}

func TestRemovedOptionIsSetIn(t *testing.T) {
	weights, _ := RemovedOptionFor("sdpulidweights", backendmode.LlamaSDCPP)
	if weights.IsSetIn(RuntimeConfig{}) {
		t.Fatal("unset sdpulidweights reported as set")
	}
	if weights.IsSetIn(RuntimeConfig{SDPulidWeights: "  "}) {
		t.Fatal("blank sdpulidweights reported as set")
	}
	if !weights.IsSetIn(RuntimeConfig{SDPulidWeights: "pulid.safetensors"}) {
		t.Fatal("sdpulidweights path not reported as set")
	}
	weight, _ := RemovedOptionFor("sdpulididweight", backendmode.LlamaSDCPP)
	if !weight.IsSetIn(RuntimeConfig{SDPulidIDWeight: 0.5}) {
		t.Fatal("numeric sdpulididweight not reported as set")
	}
	preprocess, _ := RemovedOptionFor("sdimagepreprocess", backendmode.LlamaSDCPP)
	if !preprocess.IsSetIn(RuntimeConfig{SDImagePreprocess: []any{"resize"}}) {
		t.Fatal("sdimagepreprocess rules not reported as set")
	}
}

func TestEveryRemovedOptionNamesARuntimeConfigField(t *testing.T) {
	for _, option := range RemovedOptionsFor(backendmode.LlamaSDCPP) {
		if _, ok := runtimeConfigFieldIndex(option.Key); !ok {
			t.Errorf("removed option %q has no catalog.RuntimeConfig field", option.Key)
		}
	}
}

func assertRemovedOptionEffect(t *testing.T, key string, effect RemovedOptionEffect) {
	t.Helper()
	option, ok := RemovedOptionFor(key, backendmode.LlamaSDCPP)
	if !ok {
		t.Fatalf("%s is not listed as a removed llama_sdcpp option", key)
	}
	if option.Effect != effect || option.RemovedIn == "" || option.Reason == "" {
		t.Fatalf("%s = %#v, want effect %q with version and reason", key, option, effect)
	}
}
