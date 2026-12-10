package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

type servedPaths struct {
	mu     sync.Mutex
	counts map[string]int
}

func (served *servedPaths) add(path string) {
	served.mu.Lock()
	defer served.mu.Unlock()
	served.counts[path]++
}

func (served *servedPaths) count(path string) int {
	served.mu.Lock()
	defer served.mu.Unlock()
	return served.counts[path]
}

type servingBackend struct {
	*fakeBackend
	served *servedPaths
}

func newServingBackend(t *testing.T) *servingBackend {
	t.Helper()
	served := &servedPaths{counts: map[string]int{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(readinessProbeBody(r.URL.Path)))
			return
		}
		served.add(r.URL.Path)
		switch r.URL.Path {
		case pathSystemOne:
			_, _ = w.Write([]byte(systemOneAnswerBody))
		case "/v1/chat/completions":
			_, _ = w.Write([]byte(`{"model":"backend-local","choices":[{"message":{"content":"ok"}}]}`))
		default:
			_, _ = w.Write([]byte(`{"data":[]}`))
		}
	}))
	t.Cleanup(server.Close)
	return &servingBackend{fakeBackend: &fakeBackend{url: mustParseURL(t, server.URL), healthy: true}, served: served}
}

func readinessProbeBody(path string) string {
	switch path {
	case "/api/extra/version":
		return `{"result":"KoboldCpp","embeddings":true}`
	case "/sdapi/v1/sd-models":
		return `[{"model_name":"ready"}]`
	default:
		return `{"object":"list","data":[{"id":"backend-local"}]}`
	}
}

type pooledBackend struct {
	*servingBackend
	name         string
	lane         SeparatePoolLane
	startGate    chan struct{}
	startEntered chan struct{}
	stops        atomic.Int32
}

func (backend *pooledBackend) Start(ctx context.Context) error {
	if backend.startGate == nil {
		return nil
	}
	close(backend.startEntered)
	select {
	case <-backend.startGate:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (backend *pooledBackend) Stop(context.Context) error {
	backend.stops.Add(1)
	return nil
}
