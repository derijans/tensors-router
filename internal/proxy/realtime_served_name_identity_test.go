package proxy

import (
	"testing"

	"tensors-router/internal/cluster"
)

const realtimeSharedServedName = "speech-adapter"

func vllmVoiceModelServing(publicID string, nodeID string, configHash string) cluster.Model {
	model := testClusterModel(publicID, nodeID, nodeID+"-"+publicID+"-model", configHash, cluster.SourceSlave)
	model.HasLLM = false
	model.HasVoice = true
	model.BackendMode = BackendModeVLLM
	model.VLLMTask = "speech"
	model.ServedNames = []string{realtimeSharedServedName}
	return model
}

func TestRealtimeServedNameAcrossTwoPublicIDsIsAmbiguous(t *testing.T) {
	models := []cluster.Model{
		vllmVoiceModelServing("va", "node-a", "shared-config"),
		vllmVoiceModelServing("vb", "node-a", "shared-config"),
	}

	selected, ok := registryVLLMVoiceModelForServedName(models, realtimeSharedServedName)

	if ok {
		t.Fatalf("served name shared by va and vb resolved to %q, want ambiguity", selected.PublicID)
	}
}

func TestRealtimeServedNameOnReplicasIsUnambiguous(t *testing.T) {
	models := []cluster.Model{
		vllmVoiceModelServing("va", "node-a", "shared-config"),
		vllmVoiceModelServing("va", "node-b", "shared-config"),
	}

	selected, ok := registryVLLMVoiceModelForServedName(models, realtimeSharedServedName)

	if !ok || selected.PublicID != "va" {
		t.Fatalf("selected=%q ok=%t, want replica va", selected.PublicID, ok)
	}
}
