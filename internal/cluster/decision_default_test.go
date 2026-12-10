package cluster

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tensors-router/internal/catalog"
)

const decisionDefaultTestConfig = `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf","decision_type":"clef","contextsize":4096`

func catalogModelsFromConfig(t *testing.T, modelID string, content string, nodeID string, source string) []Model {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, modelID+".kcpps"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	models, err := catalog.New(dir).List()
	if err != nil {
		t.Fatal(err)
	}
	return LocalModelsWithBackendMode(models, nodeID, "http://"+nodeID, source, BackendModeLlamaSDCPP)
}

func overTheWire(t *testing.T, snapshot Snapshot) Snapshot {
	t.Helper()
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Snapshot
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestDecisionDefaultMarkerKeepsReplicaPublicID(t *testing.T) {
	local := catalogModelsFromConfig(t, "d1-a", decisionDefaultTestConfig+`,"router_decision_default":true}`, "master", SourceMaster)
	slave := catalogModelsFromConfig(t, "d1-a", decisionDefaultTestConfig+`}`, "slave-a", SourceSlave)
	registry := NewRegistry(RoleMaster, "master", "http://master")
	if err := registry.UpdateLocal(local); err != nil {
		t.Fatal(err)
	}
	if err := registry.UpdateNode(overTheWire(t, Snapshot{ProtocolVersion: ProtocolVersion, NodeID: "slave-a", NodeURL: "http://slave-a", Models: slave})); err != nil {
		t.Fatal(err)
	}

	models := registry.Models()

	if count := countPublicID(models, "d1-a"); count != 2 || countPublicID(models, "d1-a-2") != 0 {
		t.Fatalf("replicas split by the marker: d1-a=%d d1-a-2=%d, want one public ID for both", count, countPublicID(models, "d1-a-2"))
	}
	for _, model := range models {
		if wantMarked := model.NodeID == "master"; model.DecisionDefault != wantMarked {
			t.Fatalf("node %s replica DecisionDefault=%t, want %t", model.NodeID, model.DecisionDefault, wantMarked)
		}
	}
}

func TestOlderSlaveSnapshotCountsAsUnmarked(t *testing.T) {
	var model Model
	if err := json.Unmarshal([]byte(`{"public_id":"d1-a","local_id":"d1-a","available":true}`), &model); err != nil {
		t.Fatal(err)
	}

	if model.DecisionDefault {
		t.Fatal("a snapshot without decision_default counts as marked")
	}
	encoded, err := json.Marshal(Model{PublicID: "d1-a"})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if _, present := fields["decision_default"]; present {
		t.Fatalf("an unmarked model sends decision_default: %s", encoded)
	}
}
