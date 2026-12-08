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

const routerSDServerKey = "router-launch-key"

type keyedFakeBackend struct {
	*fakeBackend
	client *http.Client
}

func (backend *keyedFakeBackend) HTTPClient() *http.Client {
	return backend.client
}

type keyHeaderTransport struct {
	key string
}

func (transport keyHeaderTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	keyed := request.Clone(request.Context())
	keyed.Header.Set("X-Api-Key", transport.key)
	return http.DefaultTransport.RoundTrip(keyed)
}

type keyedSDServer struct {
	mu       sync.Mutex
	refusals []string
}

func (server *keyedSDServer) refused() []string {
	server.mu.Lock()
	defer server.mu.Unlock()
	return append([]string(nil), server.refusals...)
}

func (server *keyedSDServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Api-Key") != routerSDServerKey {
		server.mu.Lock()
		server.refusals = append(server.refusals, r.URL.Path)
		server.mu.Unlock()
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/sdcpp/v1/img_gen" {
		_, _ = w.Write([]byte(`{"job_id":"job-a"}`))
		return
	}
	_, _ = w.Write([]byte(`[{"model_name":"ready"}]`))
}

func TestRouterReachesKeyProtectedSDServerOnEveryPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "image.kcpps"), []byte(`{"backend_mode":"llama_sdcpp","nomodel":true,"sdmodel":"dream.safetensors"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	sdServer := &keyedSDServer{}
	backendServer := httptest.NewServer(sdServer)
	t.Cleanup(backendServer.Close)
	backend := &keyedFakeBackend{
		fakeBackend: &fakeBackend{url: mustParseURL(t, backendServer.URL), healthy: true},
		client:      &http.Client{Transport: keyHeaderTransport{key: routerSDServerKey}},
	}
	service := NewService(ServiceConfig{
		TextBackend:  backend,
		ImageBackend: backend,
		BackendMode:  BackendModeLlamaSDCPP,
		Catalog:      catalog.New(dir),
		Logger:       log.New(io.Discard, "", 0),
	})
	loadWebUIForTest(t, service, "sdcpp", "", "image-dream")
	service.webUI.session.set("sdcpp", true)

	direct := modelJSONRequest("/sdcpp/v1/img_gen", `{"model":"image-dream","prompt":"cat"}`, "")
	direct.Header.Set("X-Api-Key", "client-supplied-key")
	expectProxyStatus(t, service, direct, http.StatusOK, "forwarded image job")
	webUI := httptest.NewRequest(http.MethodPost, "/router/webuis/sdcpp/sdcpp/v1/img_gen", strings.NewReader(`{"prompt":"cat"}`))
	webUI.Header.Set("Content-Type", "application/json")
	expectProxyStatus(t, service, webUI, http.StatusOK, "sd-server WebUI job")
	if refused := sdServer.refused(); len(refused) != 0 {
		t.Fatalf("router requests reached sd-server without its launch key: %v", refused)
	}
}
