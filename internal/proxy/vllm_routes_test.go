package proxy

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
	"tensors-router/internal/openai"
)

func TestVLLMInferenceAllowlist(t *testing.T) {
	allowed := []struct{ method, path string }{
		{http.MethodPost, "/v1/chat/completions"},
		{http.MethodPost, "/pooling"},
		{http.MethodPost, "/v2/embed"},
		{http.MethodPost, "/generative_scoring"},
		{http.MethodGet, "/v1/responses/resp-1"},
		{http.MethodPost, "/v1/responses/resp-1/cancel"},
	}
	for _, route := range allowed {
		if !vllmInferenceAllowed(route.method, route.path) {
			t.Fatalf("expected %s %s to be allowed", route.method, route.path)
		}
	}
	blocked := []struct{ method, path string }{
		{http.MethodGet, "/v1/chat/completions"},
		{http.MethodPost, "/rpc"},
		{http.MethodPost, "/v1/responses/resp-1/profiler"},
		{http.MethodPost, "/v1/load_lora_adapter"},
		{http.MethodPost, "/sleep"},
		{http.MethodPost, "/v1/responses/../cancel"},
		{http.MethodDelete, "/v1/responses/resp_1"},
	}
	for _, route := range blocked {
		if vllmInferenceAllowed(route.method, route.path) {
			t.Fatalf("expected %s %s to be blocked", route.method, route.path)
		}
	}
}

func TestVLLMRequestModelIDPreservesServedNames(t *testing.T) {
	servedNames := []string{"public-model", "adapter-one"}
	if got := vllmRequestModelID("adapter-one", "model", servedNames); got != "adapter-one" {
		t.Fatalf("static adapter identity was rewritten: %q", got)
	}
	if got := vllmRequestModelID("recipe-alias", "model", servedNames); got != "model" {
		t.Fatalf("router-only alias reached runtime: %q", got)
	}
}

const vllmClassificationPoolingConfig = `{"backend_mode":"vllm","vllm":{"runner":"pooling","task":"classification"}}`

const tokenizePath = "/tokenize"

func postTokenize(service *Service, body string) *httptest.ResponseRecorder {
	return postDecisionRequest(service, tokenizePath, body, nil)
}

func TestSelectorlessTokenizePrefersLoadedLocalPoolingModel(t *testing.T) {
	for _, separateEmbeddings := range []bool{false, true} {
		loadedPool := vllmClassificationPoolingConfig
		if separateEmbeddings {
			loadedPool = withSeparateEmbeddings(loadedPool)
		}
		service, runtimes := newRegistryBackedVLLMDecisionService(t, map[string]string{"a-pool": vllmClassificationPoolingConfig, "b-pool": loadedPool})
		if recorder := postTokenize(service, `{"model":"b-pool","prompt":"x"}`); recorder.Code != http.StatusOK {
			t.Fatalf("separate=%t loading b-pool: status=%d body=%s", separateEmbeddings, recorder.Code, recorder.Body.String())
		}

		recorder := postTokenize(service, `{"prompt":"x"}`)

		if recorder.Code != http.StatusOK {
			t.Fatalf("separate=%t: status=%d body=%s, want the loaded pooling model", separateEmbeddings, recorder.Code, recorder.Body.String())
		}
		bodies := runtimes.poolingRuntime(separateEmbeddings).bodies(tokenizePath)
		if len(bodies) != 2 || runtimes.requestCount() != 2 {
			t.Fatalf("separate=%t: pooling runtime received %q, want both requests there", separateEmbeddings, bodies)
		}
		if held := poolingRuntimeConfig(t, service, separateEmbeddings); held != "b-pool.kcpps" {
			t.Fatalf("separate=%t: pooling runtime holds %q after the selectorless request, want b-pool.kcpps without a switch", separateEmbeddings, held)
		}
	}
}

func poolingRuntimeConfig(t *testing.T, service *Service, separateEmbeddings bool) string {
	t.Helper()
	runtime, err := service.runtimeForBackendMode(BackendModeVLLM, embeddingsReadiness(separateEmbeddings))
	if err != nil {
		t.Fatal(err)
	}
	_, filename := runtime.state.loadedModel()
	return filename
}

func TestSelectorlessTokenizeRefusesTwoLoadedLocalPoolingModels(t *testing.T) {
	service, runtimes := newRegistryBackedVLLMDecisionService(t, map[string]string{
		"a-pool": vllmClassificationPoolingConfig,
		"b-pool": withSeparateEmbeddings(vllmClassificationPoolingConfig),
	})
	for _, modelID := range []string{"a-pool", "b-pool"} {
		if recorder := postTokenize(service, `{"model":"`+modelID+`","prompt":"x"}`); recorder.Code != http.StatusOK {
			t.Fatalf("loading %s: status=%d body=%s", modelID, recorder.Code, recorder.Body.String())
		}
	}

	recorder := postTokenize(service, `{"prompt":"x"}`)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "a-pool, b-pool") {
		t.Fatalf("status=%d body=%s, want ambiguity between the two loaded pooling models", recorder.Code, recorder.Body.String())
	}
	if count := runtimes.requestCount(); count != 2 {
		t.Fatalf("ambiguous request reached the vLLM runtimes: %d requests", count)
	}
}

func TestVLLMTaskPathCompatibilityIsExact(t *testing.T) {
	tests := []struct {
		task string
		path string
		want bool
	}{
		{"generate", "/v1/chat/completions", true},
		{"generate", "/v1/embeddings", false},
		{"embedding", "/v1/embeddings", true},
		{"embedding", "/v1/chat/completions", false},
		{"classification", "/classify", true},
		{"classification", "/v1/embeddings", false},
		{"score", "/v2/rerank", true},
		{"score", "/classify", false},
		{"pooling", "/pooling", true},
		{"pooling", "/v1/embeddings", false},
		{"pooling", "/tokenize", true},
		{"transcription", "/tokenize", false},
		{"generate", "/v1/messages/render", true},
		{"generate", "/v1/responses/render", true},
		{"generate", "/cohere/v2/chat/render", true},
		{"embedding", "/v1/responses/render", false},
		{"embedding", "/cohere/v2/chat/render", false},
		{"token_embed", pathEmbeddings, true},
		{"token_embed", pathEmbedV2, false},
		{"token_embed", "/v1/chat/completions", false},
		{"token_classify", pathPooling, true},
		{"token_classify", pathClassify, false},
		{"embedding", pathPooling, true},
		{"classification", pathPooling, true},
	}
	for _, test := range tests {
		catalogModel := catalog.Model{BackendMode: BackendModeVLLM, VLLMTask: test.task, HasLLM: true, HasEmbeddings: true}
		clusterModel := cluster.Model{BackendMode: BackendModeVLLM, VLLMTask: test.task, HasLLM: true, HasEmbeddings: true}
		if got := modelSupportsOpenAIPath(catalogModel, "", test.path); got != test.want {
			t.Errorf("catalog task=%s path=%s got=%t want=%t", test.task, test.path, got, test.want)
		}
		if got := registryModelSupportsOpenAIPath(clusterModel, test.path); got != test.want {
			t.Errorf("cluster task=%s path=%s got=%t want=%t", test.task, test.path, got, test.want)
		}
	}
}

func TestVLLMModelsIncludeRuntimeTasksAndAliases(t *testing.T) {
	configDir := t.TempDir()
	configs := map[string]string{
		"generate": `{"backend_mode":"vllm","vllm":{"task":"generate","served_names":["generate-alias"]}}`,
		"embed":    `{"backend_mode":"vllm","vllm":{"task":"embedding","served_names":["embed-alias"]}}`,
		"speech":   `{"backend_mode":"vllm","vllm":{"task":"transcription","served_names":["speech-alias"]}}`,
		"image":    `{"backend_mode":"llama-sd.cpp","nomodel":true,"sdmodel":"image.safetensors"}`,
	}
	for name, content := range configs {
		if err := os.WriteFile(filepath.Join(configDir, name+".kcpps"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	service := NewService(ServiceConfig{Catalog: catalog.New(configDir), Logger: log.New(io.Discard, "", 0)})
	defer service.Close(t.Context())
	assertVLLMModelIDs(t, service, []string{"generate", "generate-alias", "embed", "embed-alias", "speech", "speech-alias"}, []string{"image"})
}

func TestClusterVLLMModelsIncludeRuntimeTasksAndAliases(t *testing.T) {
	registry := cluster.NewRegistry(cluster.RoleMaster, "local", "http://local")
	models := []cluster.Model{
		{LocalID: "generate", Filename: "generate.kcpps", BackendMode: BackendModeVLLM, HasLLM: true, VLLMTask: "generate", ServedNames: []string{"generate-alias"}},
		{LocalID: "embed", Filename: "embed.kcpps", BackendMode: BackendModeVLLM, HasEmbeddings: true, VLLMTask: "embedding", ServedNames: []string{"embed-alias"}},
		{LocalID: "speech", Filename: "speech.kcpps", BackendMode: BackendModeVLLM, HasVoice: true, VLLMTask: "transcription", ServedNames: []string{"speech-alias"}},
		{LocalID: "other-embed", Filename: "other.kcpps", BackendMode: BackendModeKobold, HasEmbeddings: true},
	}
	if err := registry.UpdateLocal(models); err != nil {
		t.Fatal(err)
	}
	service := NewService(ServiceConfig{Registry: registry, Logger: log.New(io.Discard, "", 0)})
	defer service.Close(t.Context())
	assertVLLMModelIDs(t, service, []string{"generate", "generate-alias", "embed", "embed-alias", "speech", "speech-alias"}, []string{"other-embed"})
}

func assertVLLMModelIDs(t *testing.T, service *Service, included []string, excluded []string) {
	t.Helper()
	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/models", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected models status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response openai.ModelsResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	ids := make(map[string]bool, len(response.Data))
	for _, model := range response.Data {
		ids[model.ID] = true
	}
	for _, id := range included {
		if !ids[id] {
			t.Errorf("model %q missing from %#v", id, ids)
		}
	}
	for _, id := range excluded {
		if ids[id] {
			t.Errorf("model %q unexpectedly exposed in %#v", id, ids)
		}
	}
}

func TestSelectorlessVLLMRequestRejectsAmbiguousCatalog(t *testing.T) {
	scoringConfig := `{"backend_mode":"vllm","vllm":{"task":"generative_scoring"}}`
	service, runtimes := newRegistryBackedVLLMDecisionService(t, map[string]string{"first": scoringConfig, "second": scoringConfig})
	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/generative_scoring", strings.NewReader(`{"prompt":"hello"}`)))
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"type":"ambiguous_model_selector"`) {
		t.Fatalf("unexpected ambiguity response status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if count := runtimes.requestCount(); count != 0 {
		t.Fatalf("ambiguous request reached the vLLM runtimes %d times", count)
	}
}

func TestUninitializedVLLMInferenceReturnsServiceUnavailable(t *testing.T) {
	backendServer := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("uninitialized runtime received inference request")
	}))
	defer backendServer.Close()
	backendURL, err := url.Parse(backendServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	backend := &fakeBackend{
		url:       backendURL,
		reloadErr: func(string) error { return errors.New("backend_not_initialized") },
	}
	configDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(configDir, "model.kcpps"), []byte(`{"backend_mode":"vllm","vllm":{"task":"generate"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	service := NewService(ServiceConfig{
		BackendMode: BackendModeVLLM,
		BackendFamilies: map[string]BackendFamilyConfig{
			BackendModeVLLM: {TextBackend: backend, EmbeddingsBackend: backend, TranscriptionBackend: backend},
		},
		Catalog:   catalog.New(configDir),
		ConfigDir: configDir,
		Logger:    log.New(io.Discard, "", 0),
	})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"model","messages":[]}`))
	request.Header.Set("Content-Type", "application/json")
	service.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), `"type":"backend_not_initialized"`) {
		t.Fatalf("unexpected response status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if backend.reloads.Load() == 0 || backend.restarts.Load() == 0 {
		t.Fatalf("model lifecycle was not attempted reloads=%d restarts=%d", backend.reloads.Load(), backend.restarts.Load())
	}
}
