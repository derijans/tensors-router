package proxy

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"strings"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

func withDecisionDefaultMarker(config string) string {
	return strings.Replace(config, "{", `{"`+catalog.DecisionDefaultKey+`":true,`, 1)
}

func settledDecisionConfigsWithDBMarked() map[string]string {
	configs := twoSettledDecisionConfigs()
	configs["db"] = withDecisionDefaultMarker(configs["db"])
	return configs
}

func newMasterDecisionService(t *testing.T, local ...cluster.Model) (*Service, *cluster.Registry) {
	t.Helper()
	registry := cluster.NewRegistry(cluster.RoleMaster, "master", "http://master.invalid")
	if err := registry.UpdateLocal(local); err != nil {
		t.Fatal(err)
	}
	service := NewService(ServiceConfig{Catalog: catalog.New(t.TempDir()), Registry: registry, ClusterRole: cluster.RoleMaster, NodeID: "master", Logger: log.New(io.Discard, "", 0)})
	t.Cleanup(func() { _ = service.Close(context.Background()) })
	return service, registry
}

func slaveSnapshotOverTheWire(t *testing.T, slave registryBackedDecisionNode, nodeID string) cluster.Snapshot {
	t.Helper()
	snapshot, err := slave.service.NodeSnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	snapshot.NodeID = nodeID
	snapshot.NodeURL = "http://" + nodeID + ".invalid"
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var decoded cluster.Snapshot
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestSelectorlessSystemOnePicksMarkedConfig(t *testing.T) {
	node := newRegistryBackedDecisionService(t, settledDecisionConfigsWithDBMarked())

	postSystemOneExpectingModel(t, node, `{"questions":{}}`, "db")
}

func TestSelectorlessSystemOneMarkedBeatsLoaded(t *testing.T) {
	node := newRegistryBackedDecisionService(t, settledDecisionConfigsWithDBMarked())
	postSystemOneExpectingModel(t, node, `{"model":"da","questions":{}}`, "da")

	postSystemOneExpectingModel(t, node, `{"questions":{}}`, "db")
}

func TestDecisionDefaultMarkerDoesNotForceReload(t *testing.T) {
	identical := `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf","decision_type":"clef","contextsize":4096}`
	sharedByLaunchArguments := withRequestProfiles(catalog.RequestProfilePolicy{ShareRuntimeByLaunchArguments: true})
	node := newRegistryBackedDecisionService(t, map[string]string{"da": identical, "db": withDecisionDefaultMarker(identical)}, sharedByLaunchArguments)
	postSystemOneExpectingModel(t, node, `{"model":"da","questions":{}}`, "da")
	loadsAfterDA := node.text.reloads.Load()

	postSystemOneExpectingModel(t, node, `{"model":"db","questions":{}}`, "db")

	if loadsAfterDA != 1 || node.text.reloads.Load() != loadsAfterDA {
		t.Fatalf("backend loads after da=%d after db=%d, want one load shared by both configs", loadsAfterDA, node.text.reloads.Load())
	}
}

func TestMasterSelectsSlaveMarkedDecisionModel(t *testing.T) {
	slave := newRegistryBackedDecisionService(t, map[string]string{"z-slave": withDecisionDefaultMarker(decisionOnlyConfig)})
	master, registry := newMasterDecisionService(t, clusterDecisionModel("a-local", "master", cluster.SourceMaster, "clef"))
	if err := registry.UpdateNode(slaveSnapshotOverTheWire(t, slave, "slave-a")); err != nil {
		t.Fatal(err)
	}

	if selected, err := selectSystemOneModel(master); err != nil || selected != "z-slave" {
		t.Fatalf("selected=%q err=%v, want the decision model the slave marks as default", selected, err)
	}
}

func TestDecisionDefaultMarkerSurvivesReplicaFold(t *testing.T) {
	idleLocal := decisionModelWithHashes("d1-a", "master", "model-one", "shared-config")
	markedSlave := decisionModelWithHashes("d1-a", "slave-a", "model-one", "shared-config")
	markedSlave.DecisionDefault = true
	master, registry := newMasterDecisionService(t, idleLocal, decisionModelWithHashes("a-other", "master", "model-two", "other-config"))
	if err := registry.UpdateNode(cluster.Snapshot{ProtocolVersion: cluster.ProtocolVersion, NodeID: "slave-a", NodeURL: "http://slave-a.invalid", Models: []cluster.Model{markedSlave}}); err != nil {
		t.Fatal(err)
	}

	if selected, err := selectSystemOneModel(master); err != nil || selected != "d1-a" {
		t.Fatalf("selected=%q err=%v, want d1-a whose slave replica is marked", selected, err)
	}
}
