package proxy

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

const (
	decisionOnlyConfig  = `{"backend_mode":"llama_sdcpp","model_param":"clef.gguf","decision_type":"clef"}`
	textDecisionConfig  = `{"backend_mode":"llama_sdcpp","model_param":"granite.gguf","decision_type":"granite-switch"}`
	plainTextConfig     = `{"backend_mode":"llama_sdcpp","model_param":"plain.gguf"}`
	systemOneAnswerBody = `{"model":"backend-local","answers":{"q1":{"choice":"yes"}},"usage":{"input_tokens":12,"output_tokens":0}}`
)

type recordedLlamaRequests struct {
	mu       sync.Mutex
	requests map[string][]string
}

func (recorded *recordedLlamaRequests) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"backend-local"}]}`))
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		recorded.mu.Lock()
		if recorded.requests == nil {
			recorded.requests = map[string][]string{}
		}
		recorded.requests[r.URL.Path] = append(recorded.requests[r.URL.Path], string(body))
		recorded.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case pathSystemOne:
			_, _ = w.Write([]byte(systemOneAnswerBody))
		case "/v1/chat/completions":
			_, _ = w.Write([]byte(`{"model":"backend-local","choices":[{"message":{"content":"ok"}}]}`))
		default:
			t.Errorf("unexpected llama path %s", r.URL.Path)
		}
	}
}

func (recorded *recordedLlamaRequests) bodies(path string) []string {
	recorded.mu.Lock()
	defer recorded.mu.Unlock()
	return append([]string{}, recorded.requests[path]...)
}

func newDecisionTestService(t *testing.T, configs map[string]string) (*Service, *recordedLlamaRequests) {
	t.Helper()
	recorded := &recordedLlamaRequests{}
	service, _, _ := newSplitTestServiceWithConfigContents(t, recorded.handler(t), readyImageHandler(t), configs)
	return service, recorded
}

func postDecisionRequest(service *Service, path string, body string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, request)
	return recorder
}

func TestNamedDecisionModelReachesLlamaSystemOne(t *testing.T) {
	service, recorded := newDecisionTestService(t, map[string]string{"clef": decisionOnlyConfig})

	recorder := postDecisionRequest(service, pathSystemOne, `{"model":"clef","state":"hi","questions":{"q1":{"type":"choice"}}}`, nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	bodies := recorded.bodies(pathSystemOne)
	if len(bodies) != 1 || !strings.Contains(bodies[0], `"model":"clef"`) {
		t.Fatalf("llama runtime received %q, want one request naming the local model", bodies)
	}
	if !strings.Contains(recorder.Body.String(), `"model":"clef"`) || !strings.Contains(recorder.Body.String(), `"answers":{"q1":{"choice":"yes"}}`) {
		t.Fatalf("response model not restored or answers changed: %s", recorder.Body.String())
	}
}

func TestDecisionRoutesRefuseModelsWithoutTheMatchingCapability(t *testing.T) {
	service, recorded := newDecisionTestService(t, map[string]string{"clef": decisionOnlyConfig, "plain": plainTextConfig})

	for _, request := range []struct{ path, body string }{
		{pathSystemOne, `{"model":"plain","questions":{}}`},
		{"/v1/chat/completions", `{"model":"clef","messages":[]}`},
	} {
		recorder := postDecisionRequest(service, request.path, request.body, nil)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s %s: status=%d body=%s, want router 404", request.path, request.body, recorder.Code, recorder.Body.String())
		}
	}
	if systemOne, chat := recorded.bodies(pathSystemOne), recorded.bodies("/v1/chat/completions"); len(systemOne)+len(chat) != 0 {
		t.Fatalf("backend contacted for refused requests: systemone=%q chat=%q", systemOne, chat)
	}
}

func TestTextGeneratingDecisionModelKeepsChat(t *testing.T) {
	service, recorded := newDecisionTestService(t, map[string]string{"granite": textDecisionConfig})

	recorder := postDecisionRequest(service, "/v1/chat/completions", `{"model":"granite","messages":[]}`, nil)

	if recorder.Code != http.StatusOK || len(recorded.bodies("/v1/chat/completions")) != 1 {
		t.Fatalf("granite-switch chat status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestSelectorlessDecisionRequestPicksTheOnlyDecisionModel(t *testing.T) {
	node := newRegistryBackedDecisionService(t, map[string]string{"clef": decisionOnlyConfig, "plain": plainTextConfig})

	recorder := postDecisionRequest(node.service, pathSystemOne, `{"state":"hi","questions":{"q1":{"type":"choice"}}}`, nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if bodies := node.requests.bodies(pathSystemOne); len(bodies) != 1 || !strings.Contains(bodies[0], `"model":"clef"`) {
		t.Fatalf("llama runtime received %q, want the chosen model inserted", bodies)
	}
}

func TestSelectorlessSystemOnePicksFirstByteOrderWhenNothingMarkedOrLoaded(t *testing.T) {
	node := newRegistryBackedDecisionService(t, map[string]string{"clef": decisionOnlyConfig, "granite": textDecisionConfig})

	postSystemOneExpectingModel(t, node, `{"questions":{}}`, "clef")
}

func clusterDecisionModel(id string, nodeID string, source string, decisionType string) cluster.Model {
	model := testClusterModel(id, nodeID, nodeID+"-"+id+"-hash", id+"-config", source)
	model.BackendMode = BackendModeLlamaSDCPP
	if decisionType != "" {
		model.Capabilities.Decisions = &catalog.DecisionCapability{Type: decisionType}
	}
	return model
}

func pushSlaveDecisionSnapshot(t *testing.T, registry *cluster.Registry, decisionModelLoaded bool) {
	t.Helper()
	loaded := clusterDecisionModel("loaded", "slave-b", cluster.SourceSlave, "lev")
	loaded.Loaded = decisionModelLoaded
	oldRouter := clusterDecisionModel("old-router", "slave-b", cluster.SourceSlave, "")
	oldRouter.Loaded = true
	snapshot := cluster.Snapshot{ProtocolVersion: cluster.ProtocolVersion, NodeID: "slave-b", NodeURL: "http://slave-b.invalid", Models: []cluster.Model{loaded, oldRouter}}
	if err := registry.UpdateNode(snapshot); err != nil {
		t.Fatal(err)
	}
}

func selectSystemOneModel(service *Service) (string, error) {
	selected, _, err := service.automaticModelSelector(httptest.NewRequest(http.MethodPost, pathSystemOne, nil))
	return selected, err
}

func TestClusterDecisionSelectionUsesSlaveSnapshotFlags(t *testing.T) {
	registry := cluster.NewRegistry(cluster.RoleMaster, "master", "http://master.invalid")
	if err := registry.UpdateLocal([]cluster.Model{clusterDecisionModel("idle", "master", cluster.SourceMaster, "clef")}); err != nil {
		t.Fatal(err)
	}
	service := NewService(ServiceConfig{Catalog: catalog.New(t.TempDir()), Registry: registry, ClusterRole: cluster.RoleMaster, NodeID: "master", Logger: log.New(io.Discard, "", 0)})
	t.Cleanup(func() { _ = service.Close(context.Background()) })

	pushSlaveDecisionSnapshot(t, registry, true)
	if selected, err := selectSystemOneModel(service); err != nil || selected != "loaded" {
		t.Fatalf("selected=%q err=%v, want the decision model the slave snapshot marks loaded", selected, err)
	}
	pushSlaveDecisionSnapshot(t, registry, false)
	if selected, err := selectSystemOneModel(service); err != nil || selected != "idle" {
		t.Fatalf("selected=%q err=%v, want the first of two idle decision models by byte order", selected, err)
	}
	if err := registry.UpdateLocal(nil); err != nil {
		t.Fatal(err)
	}
	if selected, err := selectSystemOneModel(service); err != nil || selected != "loaded" {
		t.Fatalf("selected=%q err=%v, want the only decision-capable model", selected, err)
	}
}

func TestClusterRemoteDecisionRequestUsesNodeLocalModel(t *testing.T) {
	var remoteBody string
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/router/v1/node/inference"+pathSystemOne {
			t.Errorf("unexpected remote path %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		remoteBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(systemOneAnswerBody))
	}))
	defer remote.Close()
	registry := cluster.NewRegistry(cluster.RoleMaster, "master", "http://master")
	if err := registry.UpdateLocal([]cluster.Model{clusterDecisionModel("same", "master", cluster.SourceMaster, "")}); err != nil {
		t.Fatal(err)
	}
	if err := registry.UpdateNode(cluster.Snapshot{ProtocolVersion: cluster.ProtocolVersion, NodeID: "slave-a", NodeURL: remote.URL,
		Models: []cluster.Model{clusterDecisionModel("same", "slave-a", cluster.SourceSlave, "clef")}}); err != nil {
		t.Fatal(err)
	}
	service, _ := newTestServiceWithRegistry(t, registry, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("local backend contacted at %s", r.URL.Path)
	}), "secret")

	for _, body := range []string{`{"model":"same-2","questions":{}}`, `{"questions":{}}`} {
		recorder := postDecisionRequest(service, pathSystemOne, body, nil)
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"model":"same-2"`) {
			t.Fatalf("request %s: status=%d body=%s", body, recorder.Code, recorder.Body.String())
		}
		if !strings.Contains(remoteBody, `"model":"same"`) {
			t.Fatalf("request %s: remote received %s, want the node-local model", body, remoteBody)
		}
	}
}

func TestStreamedDecisionBodyNeedsSelector(t *testing.T) {
	service, recorded := newDecisionTestService(t, map[string]string{"clef": decisionOnlyConfig, "lev": strings.Replace(decisionOnlyConfig, `"clef"`, `"lev"`, 1)})
	useTinyTransportLimits(service)
	largeBody := `{"questions":{},"files":["data:text/plain;base64,` + strings.Repeat("A", 64) + `"]}`

	recorder := postDecisionRequest(service, pathSystemOne, largeBody, map[string]string{"X-Tensors-Model": "clef"})
	if recorder.Code != http.StatusOK || len(recorded.bodies(pathSystemOne)) != 1 {
		t.Fatalf("streamed body with selector: status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = postDecisionRequest(service, pathSystemOne, largeBody, nil)
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"type":"streaming_model_selector_required"`) {
		t.Fatalf("streamed body without selector: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if len(recorded.bodies(pathSystemOne)) != 1 {
		t.Fatal("ambiguous streamed request reached the backend")
	}
}
