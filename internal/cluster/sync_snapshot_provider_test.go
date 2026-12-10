package cluster

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const providedSnapshotModelID = "d1-a"

func newRegisterCapturingMaster(t *testing.T) (*httptest.Server, <-chan Snapshot) {
	t.Helper()
	registeredSnapshots := make(chan Snapshot, 16)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var snapshot Snapshot
		if err := json.NewDecoder(r.Body).Decode(&snapshot); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		select {
		case registeredSnapshots <- snapshot:
		default:
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(RegisterResponse{OK: true, ProtocolVersion: ProtocolVersion, MinimumProtocolVersion: MinimumProtocolVersion})
	}))
	t.Cleanup(server.Close)
	return server, registeredSnapshots
}

func loadedFlagProvider(registry *Registry) func(context.Context) Snapshot {
	return func(context.Context) Snapshot {
		snapshot := registry.Snapshot()
		for index := range snapshot.Models {
			snapshot.Models[index].Loaded = snapshot.Models[index].LocalID == providedSnapshotModelID
		}
		return snapshot
	}
}

func receiveRegisteredSnapshot(t *testing.T, registeredSnapshots <-chan Snapshot, label string) Snapshot {
	t.Helper()
	select {
	case snapshot := <-registeredSnapshots:
		return snapshot
	case <-time.After(time.Second):
		t.Fatalf("%s registration did not reach the master", label)
		return Snapshot{}
	}
}

func assertRegisteredModelLoaded(t *testing.T, snapshot Snapshot, label string) {
	t.Helper()
	for _, model := range snapshot.Models {
		if model.LocalID == providedSnapshotModelID {
			if !model.Loaded {
				t.Fatalf("%s registration sent %s with loaded=false, want the provider's loaded=true", label, providedSnapshotModelID)
			}
			return
		}
	}
	t.Fatalf("%s registration did not carry model %s: %#v", label, providedSnapshotModelID, snapshot.Models)
}

func TestRegistrationPushesProvidedSnapshot(t *testing.T) {
	master, registeredSnapshots := newRegisterCapturingMaster(t)
	registry := NewRegistry(RoleSlave, "slave-a", "http://slave-a")
	if err := registry.UpdateLocal([]Model{testModel(providedSnapshotModelID, "slave-a", "mhash", "chash", SourceLocal)}); err != nil {
		t.Fatal(err)
	}
	client := NewClient("", master.URL)
	logger := log.New(io.Discard, "", 0)
	config := SyncConfig{Role: RoleSlave, MasterURL: master.URL, SyncInterval: 10 * time.Millisecond, LocalSnapshot: loadedFlagProvider(registry)}

	if err := RegisterInitial(context.Background(), config, registry, client, logger); err != nil {
		t.Fatalf("initial registration failed: %v", err)
	}
	assertRegisteredModelLoaded(t, receiveRegisteredSnapshot(t, registeredSnapshots, "initial"), "initial")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	StartSync(ctx, config, registry, client, logger)
	assertRegisteredModelLoaded(t, receiveRegisteredSnapshot(t, registeredSnapshots, "loop"), "loop")
}

func TestRegistrationWithoutProviderPushesRegistrySnapshot(t *testing.T) {
	master, registeredSnapshots := newRegisterCapturingMaster(t)
	registry := NewRegistry(RoleSlave, "slave-a", "http://slave-a")
	if err := registry.UpdateLocal([]Model{testModel(providedSnapshotModelID, "slave-a", "mhash", "chash", SourceLocal)}); err != nil {
		t.Fatal(err)
	}
	config := SyncConfig{Role: RoleSlave, MasterURL: master.URL}
	if err := RegisterInitial(context.Background(), config, registry, NewClient("", master.URL), log.New(io.Discard, "", 0)); err != nil {
		t.Fatalf("initial registration failed: %v", err)
	}
	snapshot := receiveRegisteredSnapshot(t, registeredSnapshots, "initial")
	if snapshot.NodeID != "slave-a" || len(snapshot.Models) != 1 || snapshot.Models[0].LocalID != providedSnapshotModelID {
		t.Fatalf("registration without provider did not send the registry snapshot: %#v", snapshot)
	}
}

func TestOlderSlaveSnapshotWithoutRuntimeFlags(t *testing.T) {
	var snapshot Snapshot
	olderSlaveBody := `{"node_id":"slave-a","node_url":"http://slave-a","protocol_version":2,"models":[{"local_id":"d1-a","filename":"d1-a.kcpps","node_id":"slave-a","available":true,"has_llm":true}]}`
	if err := json.Unmarshal([]byte(olderSlaveBody), &snapshot); err != nil {
		t.Fatalf("older slave snapshot did not decode: %v", err)
	}
	registry := NewRegistry(RoleMaster, "master", "http://master")
	if err := registry.UpdateNode(snapshot); err != nil {
		t.Fatalf("older slave snapshot was refused: %v", err)
	}
	models := registry.Models()
	if len(models) != 1 || models[0].Loaded || models[0].EmbeddingsLoaded {
		t.Fatalf("older slave snapshot gained runtime flags: %#v", models)
	}
}
