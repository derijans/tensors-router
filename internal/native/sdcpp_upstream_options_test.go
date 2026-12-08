package native

import (
	"testing"

	"tensors-router/internal/backendmode"
	"tensors-router/internal/catalog"
	"tensors-router/internal/cook"
)

const sdServerMaster1203Options = "sd-server-master-1203-da1c031-options.txt"

var sdcppLegacyRuntimeScenarios = map[string]string{
	"legacy attention and conv booleans": `{"sdmodel":"C:/models/dream.safetensors","sdflashattention":true,"sddiffusionflashattention":true,"sddiffusionconvdirect":true,"sdvaeconvdirect":true}`,
	"legacy clip slots":                  `{"sdmodel":"C:/models/dream.safetensors","sdclip1":"C:/models/clip-l.gguf","sdclip2":"C:/models/clip-g.gguf"}`,
}

func TestSDCPPEmittedFlagsAreSDServerMaster1203Options(t *testing.T) {
	for _, definition := range cook.OptionCatalog() {
		if definition.Lane != cook.LaneImage || isRejectedSDCPPOption(definition.Key) {
			continue
		}
		key := definition.Key
		t.Run("catalog "+key, func(t *testing.T) {
			metadata := catalog.RuntimeConfig{SDModel: "C:/models/probe.safetensors"}
			field, ok := runtimeConfigField(&metadata, key)
			if !ok {
				return
			}
			setProbeValue(t, key, field)
			assertEmittedFlagsAreUpstreamOptions(t, sdcppRuntimeArguments(t, metadata), sdServerMaster1203Options)
		})
	}
	for name, raw := range sdcppLegacyRuntimeScenarios {
		t.Run(name, func(t *testing.T) {
			assertEmittedFlagsAreUpstreamOptions(t, sdcppRuntimeArguments(t, decodeScenario(t, raw)), sdServerMaster1203Options)
		})
	}
}

func isRejectedSDCPPOption(key string) bool {
	option, ok := catalog.RemovedOptionFor(key, backendmode.LlamaSDCPP)
	return ok && option.Effect == catalog.RemovedOptionRejected
}

func sdcppRuntimeArguments(t *testing.T, metadata catalog.RuntimeConfig) []string {
	t.Helper()
	args, err := sdcppArguments(metadata, sdcppTestLaunchTarget())
	if err != nil {
		t.Fatal(err)
	}
	return args
}
