package native

import (
	"testing"

	"tensors-router/internal/catalog"
)

func TestSDCPPPredictionRenamesSD3FlowToFlow(t *testing.T) {
	args := sdcppRuntimeArguments(t, catalog.RuntimeConfig{SDModel: "C:/models/sd3.safetensors", SDPrediction: "sd3_flow"})
	if !containsArgumentValue(args, "--prediction", "flow") {
		t.Fatalf("sd3_flow must reach sd-server master-1116+ as --prediction flow: %#v", args)
	}
}

func TestSDCPPPredictionPassesCurrentNamesThrough(t *testing.T) {
	args := sdcppRuntimeArguments(t, catalog.RuntimeConfig{SDModel: "C:/models/flux.safetensors", SDPrediction: "flux_flow"})
	if !containsArgumentValue(args, "--prediction", "flux_flow") {
		t.Fatalf("flux_flow was not passed through: %#v", args)
	}
}

func TestSDCPPPredictionUnsetSendsNoFlag(t *testing.T) {
	args := sdcppRuntimeArguments(t, catalog.RuntimeConfig{SDModel: "C:/models/flux.safetensors"})
	if containsArgument(args, "--prediction") {
		t.Fatalf("unset prediction still sends --prediction: %#v", args)
	}
}

func containsArgumentValue(args []string, flag string, value string) bool {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == flag && args[index+1] == value {
			return true
		}
	}
	return false
}
