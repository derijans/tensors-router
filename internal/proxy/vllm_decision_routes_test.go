package proxy

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

const (
	vllmNextTokenDecisionConfig = `{"backend_mode":"vllm","decision_type":"next-token","vllm":{"task":"generate"}}`
	vllmDecisionThreeConfig     = `{"backend_mode":"vllm","decision_type":"d3","vllm":{"task":"pooling"}}`
	vllmPlainGenerateConfig     = `{"backend_mode":"vllm","vllm":{"task":"generate"}}`
	vllmDecisionsAnswerBody     = `{"model":"served-name","answers":[{"type":"predicate","name":"is_spam","probability":0.875}],"usage":{"input_tokens":9,"output_tokens":0,"total_tokens":9}}`
	vllmDecisionsAnswers        = `"answers":[{"type":"predicate","name":"is_spam","probability":0.875}]`
)

type vllmRuntimeRecorder struct {
	mu       sync.Mutex
	requests map[string][]string
}

func (recorder *vllmRuntimeRecorder) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		recorder.mu.Lock()
		if recorder.requests == nil {
			recorder.requests = map[string][]string{}
		}
		recorder.requests[r.URL.Path] = append(recorder.requests[r.URL.Path], string(body))
		recorder.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, vllmDecisionsAnswerBody)
	}
}

func (recorder *vllmRuntimeRecorder) bodies(path string) []string {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	return append([]string{}, recorder.requests[path]...)
}

func (recorder *vllmRuntimeRecorder) requestCount() int {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	count := 0
	for _, bodies := range recorder.requests {
		count += len(bodies)
	}
	return count
}

type vllmDecisionRuntimes struct {
	text       *vllmRuntimeRecorder
	embeddings *vllmRuntimeRecorder
}

func (runtimes vllmDecisionRuntimes) requestCount() int {
	return runtimes.text.requestCount() + runtimes.embeddings.requestCount()
}

func (runtimes vllmDecisionRuntimes) poolingRuntime(separateEmbeddings bool) *vllmRuntimeRecorder {
	if separateEmbeddings {
		return runtimes.embeddings
	}
	return runtimes.text
}

func newVLLMRuntimeBackend(t *testing.T, recorder *vllmRuntimeRecorder) *fakeBackend {
	t.Helper()
	server := httptest.NewServer(recorder.handler(t))
	t.Cleanup(server.Close)
	backendURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeBackend{url: backendURL, healthy: true}
}

func newVLLMDecisionService(t *testing.T, configs map[string]string) (*Service, vllmDecisionRuntimes) {
	t.Helper()
	runtimes := vllmDecisionRuntimes{text: &vllmRuntimeRecorder{}, embeddings: &vllmRuntimeRecorder{}}
	textBackend := newVLLMRuntimeBackend(t, runtimes.text)
	embeddingsBackend := newVLLMRuntimeBackend(t, runtimes.embeddings)
	configDir := t.TempDir()
	for name, content := range configs {
		if err := os.WriteFile(filepath.Join(configDir, name+".kcpps"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	service := NewService(ServiceConfig{
		BackendMode: BackendModeVLLM,
		BackendFamilies: map[string]BackendFamilyConfig{
			BackendModeVLLM: {TextBackend: textBackend, EmbeddingsBackend: embeddingsBackend, TranscriptionBackend: textBackend},
		},
		Catalog:   catalog.New(configDir),
		ConfigDir: configDir,
		Logger:    log.New(io.Discard, "", 0),
	})
	t.Cleanup(func() { _ = service.Close(context.Background()) })
	return service, runtimes
}

func TestVLLMDecisionsReachGenerationRuntimeWithLocalModel(t *testing.T) {
	service, runtimes := newVLLMDecisionService(t, map[string]string{"decider": vllmNextTokenDecisionConfig})

	recorder := postDecisionRequest(service, pathDecisions, `{"model":"decider","input":"buy now","questions":[{"type":"predicate","name":"is_spam"}]}`, nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if bodies := runtimes.text.bodies(pathDecisions); len(bodies) != 1 || !strings.Contains(bodies[0], `"model":"decider"`) {
		t.Fatalf("generation runtime received %q, want one request naming the served model", bodies)
	}
	if !strings.Contains(recorder.Body.String(), `"model":"decider"`) || !strings.Contains(recorder.Body.String(), vllmDecisionsAnswers) {
		t.Fatalf("response model not restored or answers changed: %s", recorder.Body.String())
	}
}

func TestVLLMDecisionRoutesRefuseModelsWithoutCapability(t *testing.T) {
	service, runtimes := newVLLMDecisionService(t, map[string]string{"plain": vllmPlainGenerateConfig})

	for _, path := range []string{pathDecisions, pathSystemOne} {
		recorder := postDecisionRequest(service, path, `{"model":"plain","questions":{}}`, nil)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s: status=%d body=%s, want router 404", path, recorder.Code, recorder.Body.String())
		}
	}
	if count := runtimes.requestCount(); count != 0 {
		t.Fatalf("vLLM runtimes received %d requests for a model without decision capability", count)
	}
}

func TestVLLMPoolingDecisionModelServesOnlySystemOneOnPoolingRuntime(t *testing.T) {
	for _, separateEmbeddings := range []bool{false, true} {
		config := vllmDecisionThreeConfig
		if separateEmbeddings {
			config = withSeparateEmbeddings(config)
		}
		service, runtimes := newVLLMDecisionService(t, map[string]string{"d3": config})
		for _, path := range []string{pathPooling, pathSystemOne} {
			if recorder := postDecisionRequest(service, path, `{"model":"d3","questions":{}}`, nil); recorder.Code != http.StatusOK {
				t.Fatalf("separate=%t %s status=%d body=%s", separateEmbeddings, path, recorder.Code, recorder.Body.String())
			}
		}
		poolingRuntime, otherRuntime := runtimes.text, runtimes.embeddings
		if len(runtimes.embeddings.bodies(pathPooling)) == 1 {
			poolingRuntime, otherRuntime = runtimes.embeddings, runtimes.text
		}
		if bodies := poolingRuntime.bodies(pathSystemOne); len(bodies) != 1 || otherRuntime.requestCount() != 0 {
			t.Fatalf("separate=%t: systemone readout %q left the runtime serving /pooling", separateEmbeddings, bodies)
		}
	}
}

func TestVLLMPoolingDecisionModelRefusesDecisionsAndChat(t *testing.T) {
	service, runtimes := newVLLMDecisionService(t, map[string]string{"d3": vllmDecisionThreeConfig})

	for _, request := range []struct{ path, body string }{
		{pathDecisions, `{"model":"d3","input":"x","questions":[]}`},
		{"/v1/chat/completions", `{"model":"d3","messages":[]}`},
	} {
		recorder := postDecisionRequest(service, request.path, request.body, nil)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s: status=%d body=%s, want router 404", request.path, recorder.Code, recorder.Body.String())
		}
	}
	if count := runtimes.requestCount(); count != 0 {
		t.Fatalf("vLLM runtimes received %d requests for refused routes", count)
	}
}

func TestVLLMSystemOneForwardsChatTemplateArgumentsUnchanged(t *testing.T) {
	service, runtimes := newVLLMDecisionService(t, map[string]string{"decider": vllmNextTokenDecisionConfig})
	requestBody := `{"model":"decider","state":"hi","questions":{"q1":{"type":"choice","criteria":["yes","no"]}},"chat_template_kwargs":{"enable_thinking":false}}`

	recorder := postDecisionRequest(service, pathSystemOne, requestBody, nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	bodies := runtimes.text.bodies(pathSystemOne)
	if len(bodies) != 1 {
		t.Fatalf("generation runtime received %q", bodies)
	}
	assertSameJSON(t, bodies[0], requestBody)
}

func assertSameJSON(t *testing.T, got string, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal([]byte(got), &gotValue); err != nil {
		t.Fatalf("forwarded body is not JSON: %v %s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("forwarded body %s, want %s", got, want)
	}
}

func TestVLLMSelectorlessSystemOnePicksTheOnlyDecisionModel(t *testing.T) {
	service, runtimes := newRegistryBackedVLLMDecisionService(t, map[string]string{"decider": vllmNextTokenDecisionConfig, "plain": vllmPlainGenerateConfig})

	recorder := postDecisionRequest(service, pathSystemOne, `{"state":"hi","questions":{"q1":{"type":"choice"}}}`, nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if bodies := runtimes.text.bodies(pathSystemOne); len(bodies) != 1 || !strings.Contains(bodies[0], `"model":"decider"`) {
		t.Fatalf("generation runtime received %q, want the chosen model inserted", bodies)
	}
}

func TestVLLMSelectorlessSystemOnePicksFirstOfTwoIdleDecisionModels(t *testing.T) {
	service, runtimes := newRegistryBackedVLLMDecisionService(t, map[string]string{"decider": vllmNextTokenDecisionConfig, "d3": vllmDecisionThreeConfig})

	recorder := postDecisionRequest(service, pathSystemOne, `{"questions":{}}`, nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want d3 as the first idle decision model by byte order", recorder.Code, recorder.Body.String())
	}
	if bodies := runtimes.poolingRuntime(false).bodies(pathSystemOne); len(bodies) != 1 || !strings.Contains(bodies[0], `"model":"d3"`) || runtimes.requestCount() != 1 {
		t.Fatalf("pooling runtime received %q, want the one request on d3", bodies)
	}
}

func TestSelectorlessTokenizeStillRefusesTwoIdlePoolingModels(t *testing.T) {
	service, runtimes := newRegistryBackedVLLMDecisionService(t, map[string]string{"decider-pool": vllmDecisionThreeConfig, "d3": vllmDecisionThreeConfig})

	recorder := postDecisionRequest(service, tokenizePath, `{"prompt":"hello"}`, nil)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"type":"ambiguous_model_selector"`) {
		t.Fatalf("status=%d body=%s, want the vLLM selectorless rule to stay ambiguous", recorder.Code, recorder.Body.String())
	}
	if count := runtimes.requestCount(); count != 0 {
		t.Fatalf("ambiguous request reached the vLLM runtimes %d times", count)
	}
}

func TestSelectorlessSystemOnePrefersLoadedPoolingDecisionModel(t *testing.T) {
	for _, separateEmbeddings := range []bool{false, true} {
		decisionThree := vllmDecisionThreeConfig
		if separateEmbeddings {
			decisionThree = withSeparateEmbeddings(decisionThree)
		}
		service, runtimes := newRegistryBackedVLLMDecisionService(t, map[string]string{"a-decider": vllmNextTokenDecisionConfig, "d3": decisionThree})
		poolingRuntime := runtimes.poolingRuntime(separateEmbeddings)
		if recorder := postDecisionRequest(service, pathSystemOne, `{"model":"d3","questions":{}}`, nil); recorder.Code != http.StatusOK {
			t.Fatalf("separate=%t loading d3: status=%d body=%s", separateEmbeddings, recorder.Code, recorder.Body.String())
		}

		recorder := postDecisionRequest(service, pathSystemOne, `{"questions":{}}`, nil)

		if recorder.Code != http.StatusOK {
			t.Fatalf("separate=%t: status=%d body=%s, want the loaded pooling decision model", separateEmbeddings, recorder.Code, recorder.Body.String())
		}
		bodies := poolingRuntime.bodies(pathSystemOne)
		if len(bodies) != 2 || !strings.Contains(bodies[1], `"model":"d3"`) || runtimes.requestCount() != 2 {
			t.Fatalf("separate=%t: pooling runtime received %q, want both requests on loaded d3 there", separateEmbeddings, bodies)
		}
	}
}

func TestVLLMSelectorlessDecisionsRequiresModel(t *testing.T) {
	service, runtimes := newVLLMDecisionService(t, map[string]string{"decider": vllmNextTokenDecisionConfig})

	recorder := postDecisionRequest(service, pathDecisions, `{"input":"x","questions":[]}`, nil)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "model is required") {
		t.Fatalf("status=%d body=%s, want model is required", recorder.Code, recorder.Body.String())
	}
	if count := runtimes.requestCount(); count != 0 {
		t.Fatalf("selectorless decisions request reached the vLLM runtimes %d times", count)
	}
}

func clusterVLLMDecisionModel(id string, nodeID string, source string) cluster.Model {
	model := clusterDecisionModel(id, nodeID, source, "next-token")
	model.BackendMode = BackendModeVLLM
	model.VLLMTask = "generate"
	model.Capabilities.Decisions.GeneratesText = true
	return model
}

func TestClusterRemoteVLLMDecisionsUseNodeLocalModel(t *testing.T) {
	var remoteBody string
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/router/v1/node/inference"+pathDecisions {
			t.Errorf("unexpected remote path %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		remoteBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, vllmDecisionsAnswerBody)
	}))
	defer remote.Close()
	registry := cluster.NewRegistry(cluster.RoleMaster, "master", "http://master")
	if err := registry.UpdateLocal([]cluster.Model{clusterDecisionModel("decider", "master", cluster.SourceMaster, "")}); err != nil {
		t.Fatal(err)
	}
	if err := registry.UpdateNode(cluster.Snapshot{ProtocolVersion: cluster.ProtocolVersion, NodeID: "slave-a", NodeURL: remote.URL,
		Models: []cluster.Model{clusterVLLMDecisionModel("decider", "slave-a", cluster.SourceSlave)}}); err != nil {
		t.Fatal(err)
	}
	service, _ := newTestServiceWithRegistry(t, registry, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("local backend contacted at %s", r.URL.Path)
	}), "secret")

	recorder := postDecisionRequest(service, pathDecisions, `{"model":"decider-2","input":"buy now","questions":[]}`, nil)

	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"model":"decider-2"`) || !strings.Contains(recorder.Body.String(), vllmDecisionsAnswers) {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(remoteBody, `"model":"decider"`) {
		t.Fatalf("remote received %s, want the node-local model", remoteBody)
	}
}

func withSeparateEmbeddings(config string) string {
	return strings.Replace(config, `{"backend_mode"`, `{"run_embed_separate":true,"backend_mode"`, 1)
}
