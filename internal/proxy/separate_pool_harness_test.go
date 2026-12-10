package proxy

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
	"tensors-router/internal/modelstate"
)

type separateLaneNode struct {
	service *Service
	shared  map[string]*servingBackend
	factory *recordingSeparateFactory
}

type separateLaneSettings struct {
	limit int
	store *modelstate.Store
}

type separateLaneOption func(*separateLaneSettings)

func withSeparateLimit(limit int) separateLaneOption {
	return func(settings *separateLaneSettings) { settings.limit = limit }
}

func withSeparateOverrides(t *testing.T, modelIDs ...string) separateLaneOption {
	t.Helper()
	store, err := modelstate.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, modelID := range modelIDs {
		settings := modelstate.SeparateRuntimeSettings{RunSeparate: true, UnloadTriggers: []string{"none"}}
		if err := store.SetSeparateRuntime(context.Background(), modelID, settings); err != nil {
			t.Fatal(err)
		}
	}
	return func(settings *separateLaneSettings) { settings.store = store }
}

func newSeparateLaneNode(t *testing.T, modes []string, configs map[string]string, options ...separateLaneOption) separateLaneNode {
	t.Helper()
	settings := separateLaneSettings{limit: 5}
	for _, option := range options {
		option(&settings)
	}
	dir := t.TempDir()
	for modelID, content := range configs {
		writeProxyTestConfig(t, dir, modelID, content)
	}
	node := separateLaneNode{shared: map[string]*servingBackend{}, factory: &recordingSeparateFactory{t: t, gates: map[string]chan struct{}{}}}
	families := map[string]BackendFamilyConfig{}
	for _, mode := range modes {
		text := newServingBackend(t)
		node.shared[mode] = text
		families[mode] = BackendFamilyConfig{TextBackend: text, ImageBackend: newServingBackend(t), SeparateBackend: node.factory.build}
	}
	node.service = NewService(ServiceConfig{
		BackendMode:          modes[0],
		SeparateRuntimeLimit: settings.limit,
		BackendFamilies:      families,
		Catalog:              catalog.New(dir),
		ConfigDir:            dir,
		ModelStateStore:      settings.store,
		ClusterRole:          cluster.RoleStandalone,
		Logger:               log.New(io.Discard, "", 0),
	})
	t.Cleanup(func() { _ = node.service.Close(context.Background()) })
	return node
}

func (node separateLaneNode) post(path string, body string) *httptest.ResponseRecorder {
	return postDecisionRequest(node.service, path, body, nil)
}

func (node separateLaneNode) mustPost(t *testing.T, path string, body string) {
	t.Helper()
	if recorder := node.post(path, body); recorder.Code != http.StatusOK {
		t.Fatalf("%s %s: status=%d body=%s", path, body, recorder.Code, recorder.Body.String())
	}
}

func (node separateLaneNode) postAsync(path string, body string) <-chan *httptest.ResponseRecorder {
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- node.post(path, body) }()
	return done
}

func (node separateLaneNode) poolSize() int {
	return len(node.service.separatePool.snapshot())
}

func builtLanes(backends []*pooledBackend) []SeparatePoolLane {
	lanes := make([]SeparatePoolLane, 0, len(backends))
	for _, backend := range backends {
		lanes = append(lanes, backend.lane)
	}
	return lanes
}

func awaitResponse(t *testing.T, done <-chan *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	select {
	case recorder := <-done:
		return recorder
	case <-time.After(gatedStartTimeout):
		t.Fatal("request did not finish")
		return nil
	}
}

const (
	koboldSeparateEmbeddingsConfig = `{"backend_mode":"kobold","nomodel":true,"model":[],"embeddingsmodel":"C:/models/embed.gguf","run_embed_separate":true}`
	koboldChatConfig               = `{"backend_mode":"kobold","model_param":"C:/models/chat.gguf"}`
	residentDecisionConfig         = `{"backend_mode":"llama_sdcpp","model_param":"clef.gguf","decision_type":"clef","router_run_separate":true}`
	residentGraniteConfig          = `{"backend_mode":"llama_sdcpp","model_param":"granite.gguf","decision_type":"granite-switch","router_run_separate":true}`
	llamaChatOneConfig             = `{"backend_mode":"llama_sdcpp","model_param":"chat-one.gguf"}`
	llamaChatTwoConfig             = `{"backend_mode":"llama_sdcpp","model_param":"chat-two.gguf"}`
)
