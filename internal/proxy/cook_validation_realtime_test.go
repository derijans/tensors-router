package proxy

import (
	"encoding/json"
	"testing"

	"tensors-router/internal/cook"
)

func TestValidateLlamaRealtimeRequiresAudioProjector(t *testing.T) {
	group := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindText}}}
	llama := cookNodeFacts{backendMode: BackendModeLlamaSDCPP}

	issues := validateLlamaRealtime(group, llama, cook.Options{"realtime": json.RawMessage("true")})
	if len(issues) != 1 || issues[0].Code != "llama_realtime_needs_mmproj" || issues[0].Field != "mmproj" || issues[0].Severity != "error" {
		t.Fatalf("realtime without mmproj was not rejected: %#v", issues)
	}

	withProjector := cook.Options{"realtime": json.RawMessage("true"), "mmproj": json.RawMessage(`"lfm3-audio-mmproj.gguf"`)}
	if issues := validateLlamaRealtime(group, llama, withProjector); len(issues) != 0 {
		t.Fatalf("realtime with an audio projector was rejected: %#v", issues)
	}
	if issues := validateLlamaRealtime(group, llama, cook.Options{"realtime": json.RawMessage("false")}); len(issues) != 0 {
		t.Fatalf("disabled realtime was rejected: %#v", issues)
	}
}
