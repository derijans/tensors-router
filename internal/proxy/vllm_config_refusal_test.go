package proxy

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tensors-router/internal/vllm"
)

const (
	explicitVLLMGGUFConfig = `{"backend_mode":"vllm","model_param":"/models/tiny-q4.gguf","router_unload_policy":"all"}`
	globalVLLMGGUFConfig   = `{"model_param":"/models/tiny-q4.gguf","router_unload_policy":"all"}`
)

type recordingVLLMService struct {
	vllm.Service
	mu       sync.Mutex
	loaded   string
	events   []string
	loadFail error
}

func (service *recordingVLLMService) Load(_ context.Context, request vllm.RuntimeLoadRequest) (vllm.RuntimeStatus, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.events = append(service.events, "load "+filepath.Base(request.ConfigPath))
	if service.loadFail != nil {
		return vllm.RuntimeStatus{}, service.loadFail
	}
	if _, err := vllm.LoadModelConfig(request.ConfigPath); err != nil {
		return vllm.RuntimeStatus{}, err
	}
	service.loaded = request.ConfigPath
	return vllm.RuntimeStatus{Running: true, Healthy: true}, nil
}

func (service *recordingVLLMService) Unload(context.Context, vllm.RuntimeKind) error {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.events = append(service.events, "unload")
	service.loaded = ""
	return nil
}

func (service *recordingVLLMService) Restart(context.Context, vllm.RuntimeKind) (vllm.RuntimeStatus, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.events = append(service.events, "restart")
	return vllm.RuntimeStatus{}, errors.New("vLLM generation runtime is not loaded")
}

func (service *recordingVLLMService) Runtime(context.Context, vllm.RuntimeKind) (vllm.RuntimeStatus, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	return vllm.RuntimeStatus{Running: service.loaded != "", Healthy: service.loaded != ""}, nil
}

func (service *recordingVLLMService) recorded() []string {
	service.mu.Lock()
	defer service.mu.Unlock()
	return slices.Clone(service.events)
}

type reachableVLLMBackend struct {
	*vllm.Backend
	url *url.URL
}

func (backend reachableVLLMBackend) URL() *url.URL {
	address := *backend.url
	return &address
}

func (backend reachableVLLMBackend) HTTPClient() *http.Client { return http.DefaultClient }

func huggingFaceVLLMConfig(t *testing.T) string {
	t.Helper()
	snapshot := t.TempDir()
	for _, name := range []string{"config.json", "model.safetensors"} {
		if err := os.WriteFile(filepath.Join(snapshot, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return `{"backend_mode":"vllm","vllm":{"task":"generate","snapshot":{"path":"` + filepath.ToSlash(snapshot) + `","tree_digest":"` + strings.Repeat("a", 64) + `"}}}`
}

func newVLLMRefusalService(t *testing.T, configs map[string]string) (*Service, *recordingVLLMService, *bytes.Buffer) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	t.Cleanup(server.Close)
	runtime := &recordingVLLMService{}
	config := newRegistryBackedServiceConfig(t, configs, BackendModeVLLM)
	backend := reachableVLLMBackend{Backend: vllm.NewBackend(runtime, vllm.RuntimeGeneration, config.ConfigDir, vllm.ModelPolicy{}), url: mustParseURL(t, server.URL)}
	config.BackendFamilies = map[string]BackendFamilyConfig{
		BackendModeVLLM: {TextBackend: backend, EmbeddingsBackend: backend, TranscriptionBackend: backend},
	}
	logs := &bytes.Buffer{}
	config.Logger = log.New(logs, "", 0)
	return startRegistryBackedService(t, config, nil, nil), runtime, logs
}

func postJSON(service *Service, path string, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	service.ServeHTTP(recorder, request)
	return recorder
}

func TestVLLMRefusesAGGUFConfigWhileAnotherModelIsInUse(t *testing.T) {
	requests := map[string]string{
		"/router/v1/load":      `{"model":"gguf"}`,
		"/v1/chat/completions": `{"model":"gguf","messages":[{"role":"user","content":"hello"}]}`,
	}
	for name, ggufConfig := range map[string]string{"explicit": explicitVLLMGGUFConfig, "global": globalVLLMGGUFConfig} {
		for path, body := range requests {
			t.Run(name+" "+path, func(t *testing.T) {
				service, runtime, logs := newVLLMRefusalService(t, map[string]string{"hf": huggingFaceVLLMConfig(t), "gguf": ggufConfig})
				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				defer cancel()
				held, release, _, err := service.acquireModelConfigForBackendMode(BackendModeVLLM, ctx, "hf", "hf.kcpps", readinessText, false)
				if err != nil {
					t.Fatal(err)
				}
				defer release()

				response := postJSON(service, path, body)

				if response.Code != http.StatusBadGateway {
					t.Errorf("status = %d", response.Code)
				}
				for _, want := range []string{"gguf.kcpps", "tiny-q4.gguf", "llama_sdcpp or kobold"} {
					if !strings.Contains(response.Body.String(), want) || !strings.Contains(logs.String(), want) {
						t.Errorf("response or log does not name %q\nresponse: %s\nlog: %s", want, response.Body, logs)
					}
				}
				if events := runtime.recorded(); !slices.Equal(events, []string{"load hf.kcpps"}) {
					t.Errorf("the running model was disturbed: %v", events)
				}
				if filename := loadedFilename(held); filename != "hf.kcpps" {
					t.Errorf("the runtime holds %q after the refusal", filename)
				}
			})
		}
	}
}

func TestFailedVLLMLoadReportsItsReasonWithoutARestart(t *testing.T) {
	service, runtime, _ := newVLLMRefusalService(t, map[string]string{"hf": huggingFaceVLLMConfig(t)})
	runtime.loadFail = errors.New("no C++ compiler found")

	response := postJSON(service, "/router/v1/load", `{"model":"hf"}`)

	if body := response.Body.String(); response.Code != http.StatusBadGateway || !strings.Contains(body, "no C++ compiler found") || strings.Contains(body, "restart") {
		t.Errorf("status = %d, body = %s", response.Code, body)
	}
	if events := runtime.recorded(); !slices.Equal(events, []string{"load hf.kcpps"}) {
		t.Errorf("a failed load was followed by %v", events)
	}
}
