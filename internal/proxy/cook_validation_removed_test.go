package proxy

import (
	"encoding/json"
	"testing"

	"tensors-router/internal/cook"
)

func TestValidateRemovedBackendOptionsRejectsDGLOnlyComponents(t *testing.T) {
	issues := validateRemovedBackendOptions(imageCookGroup(), cookNodeFacts{backendMode: BackendModeLlamaSDCPP}, cook.Options{"sdpulidweights": json.RawMessage(`"pulid.safetensors"`)})
	if len(issues) != 1 || issues[0].Severity != "error" || issues[0].Code != "backend_option_removed" || issues[0].Field != "sdpulidweights" {
		t.Fatalf("sdpulidweights under llama_sdcpp was not rejected: %#v", issues)
	}
}

func TestValidateRemovedBackendOptionsKeepsKoboldPhotoMaker(t *testing.T) {
	issues := validateRemovedBackendOptions(imageCookGroup(), cookNodeFacts{backendMode: BackendModeKobold}, cook.Options{"sdphotomaker": json.RawMessage(`"photomaker.safetensors"`)})
	if len(issues) != 0 {
		t.Fatalf("KoboldCpp PhotoMaker was reported: %#v", issues)
	}
}

func TestValidateRemovedBackendOptionsWarnsForIgnoredOptions(t *testing.T) {
	for key, value := range map[string]string{
		"sdimagepreprocess": `["target=ref,mode=none"]`,
		"sdupscaler":        `"upscale.pth"`,
	} {
		issues := validateRemovedBackendOptions(imageCookGroup(), cookNodeFacts{backendMode: BackendModeLlamaSDCPP}, cook.Options{key: json.RawMessage(value)})
		if len(issues) != 1 || issues[0].Severity != "warning" || issues[0].Code != "backend_option_ignored" || issues[0].Field != key {
			t.Fatalf("%s under llama_sdcpp did not produce one ignore warning: %#v", key, issues)
		}
		if hasValidationErrors(issues) {
			t.Fatalf("ignored %s made validation fail: %#v", key, issues)
		}
	}
}

func TestValidateRemovedBackendOptionsIgnoresUnsetValues(t *testing.T) {
	issues := validateRemovedBackendOptions(imageCookGroup(), cookNodeFacts{backendMode: BackendModeLlamaSDCPP}, cook.Options{"sdpulidweights": json.RawMessage(`""`), "sdpulididweight": json.RawMessage(`0`)})
	if len(issues) != 0 {
		t.Fatalf("empty removed options were reported: %#v", issues)
	}
}

func imageCookGroup() cookGroup {
	return cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindImage}}}
}
