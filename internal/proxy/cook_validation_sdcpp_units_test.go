package proxy

import (
	"encoding/json"
	"testing"

	"tensors-router/internal/cook"
)

func TestValidateSDCPPMemoryUnitsWarnsForMiBSizedBudgets(t *testing.T) {
	llama := cookNodeFacts{backendMode: BackendModeLlamaSDCPP}
	for key, value := range map[string]string{"sdmaxvram": `8192`, "sdmaxram": `"16384"`} {
		issues := validateSDCPPMemoryUnits(imageCookGroup(), llama, cook.Options{key: json.RawMessage(value)})
		if len(issues) != 1 || issues[0].Severity != "warning" || issues[0].Code != "sdcpp_memory_unit_gib" || issues[0].Field != key {
			t.Fatalf("%s %s did not warn that sd-server reads GiB: %#v", key, value, issues)
		}
	}
}

func TestValidateSDCPPMemoryUnitsAcceptsGiBBudgets(t *testing.T) {
	llama := cookNodeFacts{backendMode: BackendModeLlamaSDCPP}
	for key, value := range map[string]string{"sdmaxvram": `8`, "sdmaxram": `"cuda0=6,vulkan0=4"`} {
		if issues := validateSDCPPMemoryUnits(imageCookGroup(), llama, cook.Options{key: json.RawMessage(value)}); len(issues) != 0 {
			t.Fatalf("%s %s was reported: %#v", key, value, issues)
		}
	}
}

func TestValidateSDCPPMemoryUnitsOnlyForLlamaSDCPP(t *testing.T) {
	kobold := cookNodeFacts{backendMode: BackendModeKobold}
	if issues := validateSDCPPMemoryUnits(imageCookGroup(), kobold, cook.Options{"sdmaxvram": json.RawMessage(`8192`)}); len(issues) != 0 {
		t.Fatalf("kobold sdmaxvram was reported: %#v", issues)
	}
}
