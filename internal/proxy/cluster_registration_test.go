package proxy

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

func TestNodeRegistrationConflictReturnsStableCodeWithoutRegistryMutation(t *testing.T) {
	backendURL, err := url.Parse("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	registry := cluster.NewRegistry(cluster.RoleMaster, "master", "http://master")
	clusterClient := cluster.NewClient("secret", "http://master")
	service := NewService(ServiceConfig{
		Backend:       &fakeBackend{url: backendURL, healthy: true},
		Catalog:       catalog.New(t.TempDir()),
		Registry:      registry,
		ClusterRole:   cluster.RoleMaster,
		ClusterToken:  "secret",
		NodeID:        "master",
		NodeURL:       "http://master",
		SlaveURLs:     []string{"http://slave-a", "http://slave-b"},
		ClusterClient: clusterClient,
		Logger:        log.New(io.Discard, "", 0),
	})
	register := func(body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/router/v1/node/register", strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer secret")
		request.Header.Set("Content-Type", "application/json")
		service.ServeHTTP(recorder, request)
		return recorder
	}
	if recorder := register(`{"node_id":"slave","node_url":"http://slave-a","protocol_version":2}`); recorder.Code != http.StatusOK {
		t.Fatalf("initial registration failed status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if _, err := clusterClient.AuthorizedBaseURL("http://slave-a"); err != nil {
		t.Fatalf("accepted node URL was not authorized: %v", err)
	}
	baselineRevision := registry.Revision()
	recorder := register(`{"node_id":"slave","node_url":"http://slave-b","protocol_version":2}`)
	if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), `"type":"cluster_error"`) || !strings.Contains(recorder.Body.String(), `"code":"duplicate_node"`) {
		t.Fatalf("unexpected conflict response status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if registry.Revision() != baselineRevision || registry.NodeURLsByID()["slave"] != "http://slave-a" {
		t.Fatalf("conflict mutated registry revision=%d urls=%#v", registry.Revision(), registry.NodeURLsByID())
	}
	if _, err := clusterClient.AuthorizedBaseURL("http://slave-b"); err == nil {
		t.Fatal("rejected node URL was authorized")
	}
}

func TestNodeRegistrationRecordsObservedPeerAddressOnlyWhenAccepted(t *testing.T) {
	backendURL, err := url.Parse("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(ServiceConfig{
		Backend:       &fakeBackend{url: backendURL, healthy: true},
		Catalog:       catalog.New(t.TempDir()),
		Registry:      cluster.NewRegistry(cluster.RoleMaster, "master", "http://master"),
		ClusterRole:   cluster.RoleMaster,
		ClusterToken:  "secret",
		NodeID:        "master",
		NodeURL:       "http://master",
		SlaveURLs:     []string{"http://slave-a:8443", "http://slave-b"},
		ClusterClient: cluster.NewClient("secret", "http://master"),
		Logger:        log.New(io.Discard, "", 0),
	})
	register := func(body string, remoteAddr string) int {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "http://master.lan:8443/router/v1/node/register", strings.NewReader(body))
		request.RemoteAddr = remoteAddr
		request.Header.Set("Authorization", "Bearer secret")
		request.Header.Set("Content-Type", "application/json")
		service.ServeHTTP(recorder, request)
		return recorder.Code
	}
	if code := register(`{"node_id":"intruder","node_url":"http://unlisted","protocol_version":2}`, "10.0.0.66:4000"); code != http.StatusBadRequest {
		t.Fatalf("unlisted node registration status %d", code)
	}
	if code := register(`{"node_id":"slave","node_url":"http://slave-a:8443","protocol_version":2}`, "10.0.0.7:4000"); code != http.StatusOK {
		t.Fatalf("registration status %d", code)
	}
	if code := register(`{"node_id":"slave","node_url":"http://slave-b","protocol_version":2}`, "10.0.0.8:4000"); code != http.StatusConflict {
		t.Fatalf("conflicting registration status %d", code)
	}
	peers := service.security.clusterPeers().list()
	want := []securityClusterPeer{{NodeID: "slave", DialHost: "slave-a", ObservedIP: "10.0.0.7", MasterHost: "master.lan"}}
	if len(peers) != 1 || peers[0] != want[0] {
		t.Fatalf("recorded peers %#v, want %#v", peers, want)
	}
}
