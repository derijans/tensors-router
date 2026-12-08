package native

import (
	"testing"

	"tensors-router/internal/catalog"
)

func TestSDCPPMaxRAMIsSentInGiB(t *testing.T) {
	for name, raw := range map[string]string{
		"number": `{"sdmodel":"C:/models/dream.safetensors","sdmaxram":16}`,
		"string": `{"sdmodel":"C:/models/dream.safetensors","sdmaxram":"16"}`,
	} {
		t.Run(name, func(t *testing.T) {
			args := sdcppRuntimeArguments(t, decodeScenario(t, raw))
			if !containsArgumentValue(args, "--max-ram", "16") {
				t.Fatalf("sdmaxram 16 did not become --max-ram 16: %#v", args)
			}
		})
	}
}

func TestSDCPPMaxRAMUnsetSendsNoFlag(t *testing.T) {
	args := sdcppRuntimeArguments(t, catalog.RuntimeConfig{SDModel: "C:/models/dream.safetensors"})
	if containsArgument(args, "--max-ram") {
		t.Fatalf("unset sdmaxram still sends --max-ram: %#v", args)
	}
}

func TestSDCPPLinearTypeIsSent(t *testing.T) {
	args := sdcppRuntimeArguments(t, catalog.RuntimeConfig{SDModel: "C:/models/dream.safetensors", SDLinearType: "dit=i8"})
	if !containsArgumentValue(args, "--linear-type", "dit=i8") {
		t.Fatalf("sdlineartype did not become --linear-type: %#v", args)
	}
}

func TestSDCPPWeightResidencyTTL(t *testing.T) {
	unset := sdcppRuntimeArguments(t, catalog.RuntimeConfig{SDModel: "C:/models/dream.safetensors"})
	if containsArgument(unset, "--weight-residency-ttl") {
		t.Fatalf("unset sdweightresidencyttl still sends --weight-residency-ttl: %#v", unset)
	}
	immediate := sdcppRuntimeArguments(t, decodeScenario(t, `{"sdmodel":"C:/models/dream.safetensors","sdweightresidencyttl":0}`))
	if !containsArgumentValue(immediate, "--weight-residency-ttl", "0") {
		t.Fatalf("sdweightresidencyttl 0 did not become --weight-residency-ttl 0: %#v", immediate)
	}
}

func TestSDCPPEagerLoadOnlyWhenEnabled(t *testing.T) {
	for name, raw := range map[string]string{
		"unset":    `{"sdmodel":"C:/models/dream.safetensors"}`,
		"disabled": `{"sdmodel":"C:/models/dream.safetensors","sdeagerload":false}`,
	} {
		t.Run(name, func(t *testing.T) {
			if args := sdcppRuntimeArguments(t, decodeScenario(t, raw)); containsArgument(args, "--eager-load") {
				t.Fatalf("%s sdeagerload still sends --eager-load: %#v", name, args)
			}
		})
	}
	enabled := sdcppRuntimeArguments(t, decodeScenario(t, `{"sdmodel":"C:/models/dream.safetensors","sdeagerload":true}`))
	if !containsArgument(enabled, "--eager-load") {
		t.Fatalf("enabled sdeagerload did not send --eager-load: %#v", enabled)
	}
}
