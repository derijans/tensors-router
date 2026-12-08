package proxy

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/catalog"
)

func TestSDServerWebUIProxyRefusesModelSelectionObject(t *testing.T) {
	service, jobs := newSDServerWebUIJobService(t)
	request := httptest.NewRequest(http.MethodPost, "/router/webuis/sdcpp/sdcpp/v1/img_gen", strings.NewReader(`{"model":{"recipe":"nucleus"},"prompt":"cat"}`))
	request.Header.Set("Content-Type", "application/json")
	expectProxyStatus(t, service, request, http.StatusBadRequest, "object model through the sd-server WebUI")
	if len(jobs) != 0 {
		t.Fatalf("sd-server received a job with a model selection object: %s", <-jobs)
	}
}

func TestSDServerWebUIProxyForwardsJobWithoutStringModel(t *testing.T) {
	service, jobs := newSDServerWebUIJobService(t)
	request := httptest.NewRequest(http.MethodPost, "/router/webuis/sdcpp/sdcpp/v1/img_gen", strings.NewReader(`{"model":"image-dream","prompt":"cat"}`))
	request.Header.Set("Content-Type", "application/json")
	expectProxyStatus(t, service, request, http.StatusOK, "string model through the sd-server WebUI")
	assertJSONObject(t, <-jobs, map[string]any{"prompt": "cat"})
}

func newSDServerWebUIJobService(t *testing.T) (*Service, chan []byte) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "image.kcpps"), []byte(`{"backend_mode":"llama_sdcpp","nomodel":true,"sdmodel":"dream.safetensors"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	jobs := make(chan []byte, 4)
	backendServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sdcpp/v1/img_gen" {
			body, _ := io.ReadAll(r.Body)
			jobs <- body
			_, _ = w.Write([]byte(`{"job_id":"job-a"}`))
			return
		}
		_, _ = w.Write([]byte(`[{"model_name":"ready"}]`))
	}))
	t.Cleanup(backendServer.Close)
	backend := &fakeBackend{url: mustParseURL(t, backendServer.URL), healthy: true}
	service := NewService(ServiceConfig{
		TextBackend:  backend,
		ImageBackend: backend,
		BackendMode:  BackendModeLlamaSDCPP,
		Catalog:      catalog.New(dir),
		Logger:       log.New(io.Discard, "", 0),
	})
	loadWebUIForTest(t, service, "sdcpp", "", "image-dream")
	service.webUI.session.set("sdcpp", true)
	return service, jobs
}
