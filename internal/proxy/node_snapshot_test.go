package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

const nodeSnapshotClusterToken = "node-snapshot-secret"

type healthProbeBlockingBackend struct {
	*fakeBackend
	blockHealthProbe atomic.Bool
}

func (backend *healthProbeBlockingBackend) Healthy(ctx context.Context) bool {
	if backend.blockHealthProbe.Load() {
		<-ctx.Done()
		return false
	}
	return backend.fakeBackend.Healthy(ctx)
}

type nodeSnapshotTestNode struct {
	service  *Service
	registry *cluster.Registry
	backend  *healthProbeBlockingBackend
}

func newNodeSnapshotTestNode(t *testing.T, config ServiceConfig, configIDs ...string) nodeSnapshotTestNode {
	t.Helper()
	configDir := t.TempDir()
	for _, configID := range configIDs {
		if err := os.WriteFile(filepath.Join(configDir, configID+".kcpps"), []byte(`{"model_param":"`+configID+`.gguf"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	modelCatalog := catalog.New(configDir)
	models, err := modelCatalog.List()
	if err != nil {
		t.Fatal(err)
	}
	registry := cluster.NewRegistry(config.ClusterRole, config.NodeID, config.NodeURL)
	if err := registry.UpdateLocal(cluster.LocalModels(models, config.NodeID, config.NodeURL, cluster.SourceLocal)); err != nil {
		t.Fatal(err)
	}
	backend := &healthProbeBlockingBackend{fakeBackend: newReadyFakeBackend(t, nil)}
	config.Backend = backend
	config.Catalog = modelCatalog
	config.Registry = registry
	config.ClusterToken = nodeSnapshotClusterToken
	config.Logger = log.New(io.Discard, "", 0)
	service := NewService(config)
	t.Cleanup(func() { _ = service.Close(context.Background()) })
	return nodeSnapshotTestNode{service: service, registry: registry, backend: backend}
}

func (node nodeSnapshotTestNode) load(t *testing.T, modelID string) {
	t.Helper()
	recorder := httptest.NewRecorder()
	node.service.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/router/v1/load", strings.NewReader(`{"model":"`+modelID+`"}`)))
	if recorder.Code != http.StatusOK {
		t.Fatalf("load %s status=%d body=%s", modelID, recorder.Code, recorder.Body.String())
	}
}

func (node nodeSnapshotTestNode) snapshot(t *testing.T, ctx context.Context) cluster.Snapshot {
	t.Helper()
	snapshot, err := node.service.NodeSnapshot(ctx)
	if err != nil {
		t.Fatalf("node snapshot failed: %v", err)
	}
	return snapshot
}

func loadedLocalIDs(models []cluster.Model, nodeID string) []string {
	loaded := []string{}
	for _, model := range models {
		if model.NodeID == nodeID && model.Loaded {
			loaded = append(loaded, model.LocalID)
		}
	}
	return loaded
}

func assertLoadedLocalIDs(t *testing.T, models []cluster.Model, nodeID string, want string, label string) {
	t.Helper()
	if loaded := loadedLocalIDs(models, nodeID); len(loaded) != 1 || loaded[0] != want {
		t.Fatalf("%s: loaded models on %s = %q, want only %q", label, nodeID, loaded, want)
	}
}

func TestNodeSnapshotMarksLoadedLocalConfig(t *testing.T) {
	node := newNodeSnapshotTestNode(t, ServiceConfig{ClusterRole: cluster.RoleStandalone, NodeID: "node-a", NodeURL: "http://node-a.invalid"}, "da", "db")
	node.load(t, "db")

	snapshot := node.snapshot(t, context.Background())
	assertLoadedLocalIDs(t, snapshot.Models, "node-a", "db", "NodeSnapshot")

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/router/v1/node/models", nil)
	request.Header.Set("Authorization", "Bearer "+nodeSnapshotClusterToken)
	node.service.ServeHTTP(recorder, request)
	want, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusOK || !bytes.Equal(bytes.TrimSpace(recorder.Body.Bytes()), want) {
		t.Fatalf("node models endpoint differs from NodeSnapshot status=%d\n got: %s\nwant: %s", recorder.Code, recorder.Body.String(), want)
	}
}

func TestNodeSnapshotBoundsBlockedHealthProbe(t *testing.T) {
	node := newNodeSnapshotTestNode(t, ServiceConfig{ClusterRole: cluster.RoleSlave, NodeID: "slave-a", NodeURL: "http://slave-a.invalid"}, "da", "db")
	node.load(t, "db")
	node.backend.blockHealthProbe.Store(true)

	snapshots := make(chan cluster.Snapshot, 1)
	go func() {
		snapshot, _ := node.service.NodeSnapshot(context.Background())
		snapshots <- snapshot
	}()
	select {
	case snapshot := <-snapshots:
		if loaded := loadedLocalIDs(snapshot.Models, "slave-a"); len(loaded) != 0 {
			t.Fatalf("blocked health probe reported loaded models %q", loaded)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("NodeSnapshot did not return within 3s while the backend health probe was blocked")
	}
}

func TestMasterKeepsLoadedAcrossPollAndPush(t *testing.T) {
	var slave, master nodeSnapshotTestNode
	slaveServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { slave.service.ServeHTTP(w, r) }))
	t.Cleanup(slaveServer.Close)
	masterServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { master.service.ServeHTTP(w, r) }))
	t.Cleanup(masterServer.Close)
	slave = newNodeSnapshotTestNode(t, ServiceConfig{ClusterRole: cluster.RoleSlave, NodeID: "slave-a", NodeURL: slaveServer.URL}, "d1-a", "d1-b")
	master = newNodeSnapshotTestNode(t, ServiceConfig{
		ClusterRole:   cluster.RoleMaster,
		NodeID:        "master",
		NodeURL:       masterServer.URL,
		SlaveURLs:     []string{slaveServer.URL},
		ClusterClient: cluster.NewClient(nodeSnapshotClusterToken, masterServer.URL),
	})
	slave.load(t, "d1-b")

	client := cluster.NewClient(nodeSnapshotClusterToken, masterServer.URL, slaveServer.URL)
	logger := log.New(io.Discard, "", 0)
	ctx := context.Background()
	pushConfig := cluster.SyncConfig{Role: cluster.RoleSlave, MasterURL: masterServer.URL, LocalSnapshot: func(ctx context.Context) cluster.Snapshot { return slave.snapshot(t, ctx) }}
	pollConfig := cluster.SyncConfig{Role: cluster.RoleMaster, SlaveURLs: []string{slaveServer.URL}}
	push := func() {
		if err := cluster.RegisterInitial(ctx, pushConfig, slave.registry, client, logger); err != nil {
			t.Fatalf("slave push failed: %v", err)
		}
	}

	push()
	assertLoadedLocalIDs(t, master.registry.Models(), "slave-a", "d1-b", "after push")
	cluster.SyncConfiguredSlaves(ctx, pollConfig, master.registry, client, logger)
	assertLoadedLocalIDs(t, master.registry.Models(), "slave-a", "d1-b", "after poll")
	push()
	assertLoadedLocalIDs(t, master.registry.Models(), "slave-a", "d1-b", "after second push")
}
