package proxy

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tensors-router/internal/backendmode"
	"tensors-router/internal/catalog"
)

const recoveryStatusRequestPath = "/sdapi/v1/recovery-status?genkey=g1"

func serveRecoveryStatus(service *Service) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, recoveryStatusRequestPath, nil))
	return recorder
}

func generateImageWith(service *Service, imageID string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/sdapi/v1/txt2img", strings.NewReader(`{"sd_model_checkpoint":"`+imageID+`","prompt":"cat"}`))
	request.Header.Set("Content-Type", "application/json")
	service.ServeHTTP(recorder, request)
	return recorder
}

func writeTestConfigs(t *testing.T, configs map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for modelID, content := range configs {
		if err := os.WriteFile(filepath.Join(dir, modelID+".kcpps"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRecoveryStatusWithNothingLoadedAnswersUnknownWithoutABackend(t *testing.T) {
	var recorded recordedBackendRequests
	service, textBackend, imageBackend := newSplitTestServiceWithConfigContents(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorded.add(r)
	}), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorded.add(r)
	}), map[string]string{"image": interruptTestImageConfig})

	recorder := serveRecoveryStatus(service)

	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != `{"status":"unknown"}` {
		t.Fatalf("recovery-status status=%d body=%s, want 200 unknown", recorder.Code, recorder.Body.String())
	}
	if requests := recorded.list(); len(requests) != 0 {
		t.Fatalf("recovery-status with nothing loaded reached a backend: %v", requests)
	}
	if loads := imageBackend.reloads.Load() + imageBackend.restarts.Load() + textBackend.reloads.Load() + textBackend.restarts.Load(); loads != 0 {
		t.Fatalf("recovery-status loaded or restarted a backend %d times", loads)
	}
}

func TestRecoveryStatusReachesTheImageRuntimeWhileASwitchWaitsForAGeneration(t *testing.T) {
	generationStarted := make(chan struct{})
	recoveryArrived := make(chan struct{})
	var startOnce, recoveryOnce sync.Once
	var generationOverlappedRecovery atomic.Bool
	service, _, imageBackend := newSplitTestServiceWithConfigContents(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("text backend received %s", r.URL.Path)
	}), readySDServer(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sdapi/v1/txt2img":
			startOnce.Do(func() { close(generationStarted) })
			select {
			case <-recoveryArrived:
				generationOverlappedRecovery.Store(true)
			case <-time.After(2 * time.Second):
			}
			_, _ = w.Write([]byte(`{}`))
		case "/sdapi/v1/recovery-status":
			if r.URL.Query().Get("genkey") != "g1" {
				t.Errorf("recovery-status lost its genkey: %s", r.URL.RawQuery)
			}
			recoveryOnce.Do(func() { close(recoveryArrived) })
			_, _ = w.Write([]byte(`{"status":"running"}`))
		}
	}), map[string]string{"image": interruptTestImageConfig, "other": interruptTestImageConfig})

	generationDone := make(chan *httptest.ResponseRecorder, 1)
	go func() { generationDone <- generateImageWith(service, "image-dream") }()
	<-generationStarted
	switchDone := make(chan *httptest.ResponseRecorder, 1)
	go func() { switchDone <- generateImageWith(service, "other-dream") }()
	time.Sleep(100 * time.Millisecond)

	recorder := serveRecoveryStatus(service)

	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"running"`) {
		t.Fatalf("recovery-status status=%d body=%s, want the backend answer", recorder.Code, recorder.Body.String())
	}
	<-generationDone
	<-switchDone
	if !generationOverlappedRecovery.Load() {
		t.Fatal("recovery-status waited behind the generation and the pending switch")
	}
	const imageLoadThenOtherLoad = 2
	if reloads := imageBackend.reloads.Load(); reloads != imageLoadThenOtherLoad {
		t.Fatalf("image config reloads = %d, want %d: recovery-status loaded a config", reloads, imageLoadThenOtherLoad)
	}
}

func TestRecoveryStatusReachesAKoboldImageModelUnderALlamaSDCPPDefault(t *testing.T) {
	var koboldRequests recordedBackendRequests
	koboldServer := httptest.NewServer(readySDServer(func(w http.ResponseWriter, r *http.Request) {
		koboldRequests.add(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"complete"}`))
	}))
	t.Cleanup(koboldServer.Close)
	llamaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("llama_sdcpp text backend received %s", r.URL.Path)
	}))
	t.Cleanup(llamaServer.Close)
	sdServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("sd-server received %s", r.URL.Path)
	}))
	t.Cleanup(sdServer.Close)
	koboldBackend := &fakeBackend{url: mustParseURL(t, koboldServer.URL), healthy: true}
	configDir := writeTestConfigs(t, map[string]string{"kimage": `{"backend_mode":"kobold","nomodel":true,"sdmodel":"dream.safetensors"}`})
	service := NewService(ServiceConfig{
		Backend:     &fakeBackend{url: mustParseURL(t, llamaServer.URL), healthy: true},
		BackendMode: backendmode.LlamaSDCPP,
		BackendFamilies: map[string]BackendFamilyConfig{
			backendmode.Kobold: {TextBackend: koboldBackend},
			backendmode.LlamaSDCPP: {
				TextBackend:  &fakeBackend{url: mustParseURL(t, llamaServer.URL), healthy: true},
				ImageBackend: &fakeBackend{url: mustParseURL(t, sdServer.URL), healthy: true},
			},
		},
		Catalog: catalog.New(configDir),
		Logger:  log.New(io.Discard, "", 0),
	})
	if recorder := generateImageWith(service, "kimage-dream"); recorder.Code != http.StatusOK {
		t.Fatalf("kobold txt2img status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder := serveRecoveryStatus(service)

	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"complete"`) {
		t.Fatalf("recovery-status status=%d body=%s, want the KoboldCpp answer", recorder.Code, recorder.Body.String())
	}
	if !koboldRequests.contains("GET /sdapi/v1/recovery-status") {
		t.Fatalf("KoboldCpp did not receive recovery-status: %v", koboldRequests.list())
	}
}
