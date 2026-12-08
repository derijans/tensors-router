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
	"testing"

	"tensors-router/internal/catalog"
)

var llamaServerToolTaskRequests = []struct {
	method string
	path   string
}{
	{http.MethodGet, "/tools/tasks/events"},
	{http.MethodGet, "/tools/tasks/output"},
	{http.MethodPost, "/tools/tasks"},
	{http.MethodDelete, "/tools/tasks"},
	{http.MethodGet, "/tools"},
	{http.MethodPost, "/tools"},
	{http.MethodGet, "/models/sse"},
}

func TestLlamaToolTaskPathsAreNotPublic(t *testing.T) {
	service, forwarded := newLoadedLlamaServerTestService(t)

	for _, request := range llamaServerToolTaskRequests {
		recorder := httptest.NewRecorder()
		service.ServeHTTP(recorder, httptest.NewRequest(request.method, request.path, strings.NewReader(`{"model":"text"}`)))
		if recorder.Code != http.StatusNotFound || !strings.Contains(recorder.Body.String(), "not_found") {
			t.Fatalf("%s %s: status=%d body=%s, want 404 not_found", request.method, request.path, recorder.Code, recorder.Body.String())
		}
	}
	if paths := forwarded(); len(paths) != 0 {
		t.Fatalf("llama-server shell-task plumbing reached the backend on the public API: %v", paths)
	}
}

func TestLlamaWebUIProxyReachesToolTasks(t *testing.T) {
	service, forwarded := newLoadedLlamaServerTestService(t)

	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/router/webuis/llama/tools/tasks/output?id=1", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("WebUI proxy status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if paths := forwarded(); len(paths) != 1 || paths[0] != "/tools/tasks/output" {
		t.Fatalf("forwarded paths = %v, want the llama-server task output path", paths)
	}
}

func newLoadedLlamaServerTestService(t *testing.T) (*Service, func() []string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "text.kcpps"), []byte(`{"backend_mode":"llama_sdcpp","model_param":"text.gguf"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var mutex sync.Mutex
	var forwardedPaths []string
	backendServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/models" {
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"ready"}]}`))
			return
		}
		mutex.Lock()
		forwardedPaths = append(forwardedPaths, r.URL.Path)
		mutex.Unlock()
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(backendServer.Close)

	backend := &fakeBackend{url: mustParseURL(t, backendServer.URL), healthy: true}
	service := NewService(ServiceConfig{
		TextBackend: backend,
		BackendMode: BackendModeLlamaSDCPP,
		Catalog:     catalog.New(dir),
		Logger:      log.New(io.Discard, "", 0),
	})
	loadWebUIForTest(t, service, "llama", "text", "")
	service.webUI.session.set("llama", true)
	return service, func() []string {
		mutex.Lock()
		defer mutex.Unlock()
		return append([]string(nil), forwardedPaths...)
	}
}
