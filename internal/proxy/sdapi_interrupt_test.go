package proxy

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

const interruptTestImageConfig = `{"backend_mode":"llama_sdcpp","nomodel":true,"sdmodel":"dream.safetensors"}`

type recordedBackendRequests struct {
	mutex    sync.Mutex
	requests []string
}

func (recorded *recordedBackendRequests) add(r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	recorded.mutex.Lock()
	defer recorded.mutex.Unlock()
	recorded.requests = append(recorded.requests, r.Method+" "+r.URL.Path+" "+string(body))
}

func (recorded *recordedBackendRequests) list() []string {
	recorded.mutex.Lock()
	defer recorded.mutex.Unlock()
	return append([]string(nil), recorded.requests...)
}

func (recorded *recordedBackendRequests) contains(prefix string) bool {
	for _, request := range recorded.list() {
		if strings.HasPrefix(request, prefix) {
			return true
		}
	}
	return false
}

func readySDServer(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/sdapi/v1/sd-models" {
			_, _ = w.Write([]byte(`[{"model_name":"ready"}]`))
			return
		}
		handler(w, r)
	}
}

func serveInterrupt(t *testing.T, service *Service, path string, token string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"genkey":"g1"}`))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	service.ServeHTTP(recorder, request)
	return recorder
}

func requireEmptyInterruptAnswer(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != "{}" {
		t.Fatalf("interrupt status=%d body=%s, want 200 {}", recorder.Code, recorder.Body.String())
	}
}

func generateImage(t *testing.T, service *Service) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/sdapi/v1/txt2img", strings.NewReader(`{"sd_model_checkpoint":"image-dream","prompt":"cat"}`))
	request.Header.Set("Content-Type", "application/json")
	service.ServeHTTP(recorder, request)
	return recorder
}

func TestImageInterruptWithNothingLoadedAnswersWithoutStartingABackend(t *testing.T) {
	var recorded recordedBackendRequests
	service, textBackend, imageBackend := newSplitTestServiceWithConfigContents(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorded.add(r)
	}), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorded.add(r)
	}), map[string]string{"image": interruptTestImageConfig})

	requireEmptyInterruptAnswer(t, serveInterrupt(t, service, "/sdapi/v1/interrupt", ""))

	if requests := recorded.list(); len(requests) != 0 {
		t.Fatalf("interrupt with nothing loaded reached a backend: %v", requests)
	}
	if loads := imageBackend.reloads.Load() + imageBackend.restarts.Load() + textBackend.reloads.Load() + textBackend.restarts.Load(); loads != 0 {
		t.Fatalf("interrupt loaded or restarted a backend %d times", loads)
	}
}

func TestImageInterruptReachesTheLoadedImageRuntime(t *testing.T) {
	var recorded recordedBackendRequests
	service, _, imageBackend := newSplitTestServiceWithConfigContents(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("text backend received %s", r.URL.Path)
	}), readySDServer(func(w http.ResponseWriter, r *http.Request) {
		recorded.add(r)
		_, _ = w.Write([]byte(`{}`))
	}), map[string]string{"image": interruptTestImageConfig})
	if recorder := generateImage(t, service); recorder.Code != http.StatusOK {
		t.Fatalf("txt2img status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	reloadsAfterGeneration := imageBackend.reloads.Load()

	requireEmptyInterruptAnswer(t, serveInterrupt(t, service, "/sdapi/v1/interrupt", ""))

	if !recorded.contains(`POST /sdapi/v1/interrupt {"genkey":"g1"}`) {
		t.Fatalf("loaded sd-server did not receive the interrupt: %v", recorded.list())
	}
	if imageBackend.reloads.Load() != reloadsAfterGeneration {
		t.Fatal("interrupt reloaded the image config")
	}
}

func TestImageInterruptReachesTheBackendWhileAGenerationHoldsTheLane(t *testing.T) {
	generationStarted := make(chan struct{})
	interruptArrived := make(chan struct{})
	var startOnce, interruptOnce sync.Once
	var generationStoppedByInterrupt atomic.Bool
	service, _, _ := newSplitTestServiceWithConfigContents(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("text backend received %s", r.URL.Path)
	}), readySDServer(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sdapi/v1/txt2img":
			startOnce.Do(func() { close(generationStarted) })
			select {
			case <-interruptArrived:
				generationStoppedByInterrupt.Store(true)
			case <-time.After(2 * time.Second):
			}
		case "/sdapi/v1/interrupt":
			interruptOnce.Do(func() { close(interruptArrived) })
		}
		_, _ = w.Write([]byte(`{}`))
	}), map[string]string{"image": interruptTestImageConfig})

	generationDone := make(chan *httptest.ResponseRecorder, 1)
	go func() { generationDone <- generateImage(t, service) }()
	select {
	case <-generationStarted:
	case recorder := <-generationDone:
		t.Fatalf("txt2img finished before reaching the backend: status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	requireEmptyInterruptAnswer(t, serveInterrupt(t, service, "/sdapi/v1/interrupt", ""))
	recorder := <-generationDone
	if recorder.Code != http.StatusOK {
		t.Fatalf("txt2img status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !generationStoppedByInterrupt.Load() {
		t.Fatal("interrupt waited for the running generation instead of reaching the backend during it")
	}
}

func TestImageInterruptFansOutToClusterNodesHoldingAnImageModel(t *testing.T) {
	var imageNodeRequests, textNodeRequests recordedBackendRequests
	var imageNodeAuthorization string
	imageNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		imageNodeAuthorization = r.Header.Get("Authorization")
		imageNodeRequests.add(r)
		http.Error(w, "node failure", http.StatusInternalServerError)
	}))
	t.Cleanup(imageNode.Close)
	textNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		textNodeRequests.add(r)
	}))
	t.Cleanup(textNode.Close)

	registry := cluster.NewRegistry(cluster.RoleMaster, "master", "http://master")
	imageModel := testClusterImageModel("painter", "node-image", "hash-image", "config-image", cluster.SourceSlave, "dream")
	imageModel.NodeURL = imageNode.URL
	textModel := testClusterModel("talker", "node-text", "hash-text", "config-text", cluster.SourceSlave)
	textModel.NodeURL = textNode.URL
	for _, snapshot := range []cluster.Snapshot{
		{ProtocolVersion: cluster.ProtocolVersion, NodeID: "node-image", NodeURL: imageNode.URL, Models: []cluster.Model{imageModel}},
		{ProtocolVersion: cluster.ProtocolVersion, NodeID: "node-text", NodeURL: textNode.URL, Models: []cluster.Model{textModel}},
	} {
		if err := registry.UpdateNode(snapshot); err != nil {
			t.Fatal(err)
		}
	}
	service := NewService(ServiceConfig{
		Backend:       &fakeBackend{url: mustParseURL(t, "http://local-backend"), healthy: true},
		Catalog:       catalog.New(t.TempDir()),
		Registry:      registry,
		ClusterRole:   cluster.RoleMaster,
		NodeID:        "master",
		NodeURL:       "http://master",
		ClusterToken:  "secret",
		ClusterClient: cluster.NewClient("secret"),
		Logger:        log.New(io.Discard, "", 0),
	})

	requireEmptyInterruptAnswer(t, serveInterrupt(t, service, "/sdapi/v1/interrupt", ""))

	if !imageNodeRequests.contains("POST " + nodeImageInterruptPath) {
		t.Fatalf("image node requests = %v, want the node interrupt route", imageNodeRequests.list())
	}
	if imageNodeAuthorization != "Bearer secret" {
		t.Fatalf("image node authorization = %q, want the cluster token", imageNodeAuthorization)
	}
	if requests := textNodeRequests.list(); len(requests) != 0 {
		t.Fatalf("node without an image model received %v", requests)
	}
}

func TestNodeImageInterruptRouteRequiresTheClusterToken(t *testing.T) {
	var recorded recordedBackendRequests
	service, _ := newTestServiceWithRegistry(t, cluster.NewRegistry(cluster.RoleSlave, "node", "http://node"), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorded.add(r)
	}), "secret")

	if recorder := serveInterrupt(t, service, nodeImageInterruptPath, ""); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("node interrupt without token status=%d body=%s, want 401", recorder.Code, recorder.Body.String())
	}
	if recorder := serveInterrupt(t, service, nodeImageInterruptPath, "wrong"); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("node interrupt with a wrong token status=%d body=%s, want 401", recorder.Code, recorder.Body.String())
	}
	requireEmptyInterruptAnswer(t, serveInterrupt(t, service, nodeImageInterruptPath, "secret"))
	if requests := recorded.list(); len(requests) != 0 {
		t.Fatalf("node interrupt with nothing loaded reached the backend: %v", requests)
	}
}
