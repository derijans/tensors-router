package vllmconvert

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tensors-router/internal/cluster"
	"tensors-router/internal/openai"
	"tensors-router/internal/siteapi"
)

func masterFor(t *testing.T, node http.Handler) *harness {
	t.Helper()
	slave := httptest.NewServer(node)
	t.Cleanup(slave.Close)
	client := cluster.NewClient("cluster-token")
	if err := client.AllowBaseURLs(slave.URL); err != nil {
		t.Fatal(err)
	}
	harness := newHarness(t, vllmFor("cuda", "0.0.5"))
	harness.deps.client, harness.deps.nodeURLs = client, map[string]string{"node-b": slave.URL}
	return harness
}

func TestConversionOnASlaveIsDoneByTheSlave(t *testing.T) {
	slave := newHarness(t, vllmFor("cuda", "0.0.5"))
	slave.deps.slave = true
	slave.writeConfig("old", slave.configFor(ggufFile(t, slave.models, "a.gguf", "qwen3", 2), ""))
	master := masterFor(t, slaveAs(slave, "node-b"))

	var draft siteapi.VLLMConversionDraft
	master.post("/drafts", siteapi.VLLMConversionRequest{NodeID: "node-b"}, &draft)
	for name, content := range smallQwenFiles("x") {
		target := uploadTarget{nodeID: "node-b", draftID: draft.ID, name: name}
		if received := master.send(http.MethodPut, SitePath+uploadPath+target.query(), strings.NewReader(content)); received.status != http.StatusOK {
			t.Fatalf("upload: %d %s", received.status, received.body)
		}
	}
	var preview siteapi.VLLMConversionPreview
	master.post("/preview", siteapi.VLLMConversionRequest{NodeID: "node-b", Config: "old", DraftID: draft.ID}, &preview)
	received := master.post("/apply", siteapi.VLLMConversionRequest{NodeID: "node-b", Config: "old", DraftID: draft.ID, ConfigSHA256: preview.ConfigSHA256, Name: preview.Name}, nil)

	if received.status != http.StatusOK || slave.readConfig("old-vllm") == "" || master.readConfig("old-vllm") != "" {
		t.Fatalf("%d %s, slave has the config: %v", received.status, received.body, slave.readConfig("old-vllm") != "")
	}
}

type slaveDeps struct {
	*fakeDeps
	name string
}

func (deps slaveDeps) NodeID() string { return deps.name }

func slaveAs(slave *harness, name string) http.Handler {
	component := New(slaveDeps{slave.deps, name}, slave.component.options, log.New(io.Discard, "", 0))
	slave.t.Cleanup(func() { _ = component.Close(slave.t.Context()) })
	mux := http.NewServeMux()
	for _, route := range component.Routes() {
		mux.HandleFunc(route.Method+" "+route.Path, route.Handler)
	}
	return mux
}

func TestOlderSlaveGivesAClearMessage(t *testing.T) {
	master := masterFor(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { openai.WriteEndpointNotFound(w) }))
	received := master.post("/preview", siteapi.VLLMConversionRequest{NodeID: "node-b", Config: "old"}, nil)
	if received.status != http.StatusNotImplemented || received.code != "node_update_required" {
		t.Fatalf("%d %s", received.status, received.body)
	}
}

func TestSiteRoutesDoNotExistOnASlave(t *testing.T) {
	harness := newHarness(t, vllmFor("cuda", "0.0.5"))
	harness.deps.slave = true
	if received := harness.post("/preview", siteapi.VLLMConversionRequest{Config: "old"}, nil); received.status != http.StatusNotFound {
		t.Fatalf("%d %s", received.status, received.body)
	}
}
