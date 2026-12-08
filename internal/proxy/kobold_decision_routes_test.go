package proxy

import (
	"bytes"
	"encoding/binary"
	"io"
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

	"tensors-router/internal/catalog"
)

const (
	koboldDecisionOnlyConfig = `{"backend_mode":"kobold","model_param":"clef.gguf","decision_type":"clef"}`
	koboldDefaultModeConfig  = `{"model_param":"laya.gguf","decision_type":"laya"}`
	koboldTextDecisionConfig = `{"backend_mode":"kobold","model_param":"granite.gguf","decision_type":"granite-switch"}`
)

type recordedKoboldRequests struct {
	mu    sync.Mutex
	paths []string
}

func (recorded *recordedKoboldRequests) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		recorded.mu.Lock()
		recorded.paths = append(recorded.paths, r.Method+" "+r.URL.Path)
		recorded.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"backend-local","choices":[{"message":{"content":"ok"}}]}`))
	}
}

func (recorded *recordedKoboldRequests) snapshot() []string {
	recorded.mu.Lock()
	defer recorded.mu.Unlock()
	return append([]string{}, recorded.paths...)
}

func newKoboldDecisionTestService(t *testing.T, configs map[string]string) (*Service, *fakeBackend, *recordedKoboldRequests) {
	t.Helper()
	recorded := &recordedKoboldRequests{}
	service, backend := newTestServiceWithConfigContents(t, recorded.handler(), configs)
	if service.backendMode != BackendModeKobold {
		t.Fatalf("router default backend mode=%q, want kobold", service.backendMode)
	}
	return service, backend, recorded
}

func TestKoboldDecisionModelsGetNoDecisionRoutes(t *testing.T) {
	service, backend, recorded := newKoboldDecisionTestService(t, map[string]string{
		"clef": koboldDecisionOnlyConfig,
		"laya": koboldDefaultModeConfig,
	})

	for _, request := range []struct{ path, body string }{
		{pathSystemOne, `{"model":"clef","state":"hi","questions":{"q1":{"type":"choice"}}}`},
		{pathDecisions, `{"model":"clef","input":"hi"}`},
		{pathSystemOne, `{"model":"laya","state":"hi","questions":{"q1":{"type":"choice"}}}`},
	} {
		recorder := postDecisionRequest(service, request.path, request.body, nil)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s %s: status=%d body=%s, want router 404", request.path, request.body, recorder.Code, recorder.Body.String())
		}
	}
	if paths := recorded.snapshot(); len(paths) != 0 || backend.reloads.Load() != 0 || backend.restarts.Load() != 0 {
		t.Fatalf("KoboldCpp contacted for refused decision requests: paths=%q reloads=%d restarts=%d", paths, backend.reloads.Load(), backend.restarts.Load())
	}
}

func TestKoboldDecisionOnlyModelRefusesChatWithoutLoading(t *testing.T) {
	service, backend, recorded := newKoboldDecisionTestService(t, map[string]string{"clef": koboldDecisionOnlyConfig})

	recorder := postDecisionRequest(service, "/v1/chat/completions", `{"model":"clef","messages":[]}`, nil)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s, want router 404", recorder.Code, recorder.Body.String())
	}
	if paths := recorded.snapshot(); len(paths) != 0 || backend.reloads.Load() != 0 || backend.restarts.Load() != 0 {
		t.Fatalf("decision-only model loaded for chat: paths=%q reloads=%d restarts=%d", paths, backend.reloads.Load(), backend.restarts.Load())
	}
}

func TestKoboldTextGeneratingDecisionModelKeepsChat(t *testing.T) {
	service, _, recorded := newKoboldDecisionTestService(t, map[string]string{"granite": koboldTextDecisionConfig})

	recorder := postDecisionRequest(service, "/v1/chat/completions", `{"model":"granite","messages":[]}`, nil)

	if recorder.Code != http.StatusOK || !slices.Contains(recorded.snapshot(), "POST /v1/chat/completions") {
		t.Fatalf("granite-switch chat under KoboldCpp status=%d body=%s paths=%q", recorder.Code, recorder.Body.String(), recorded.snapshot())
	}
}

func TestSiteCookRejectsKoboldDecisionOnlyModel(t *testing.T) {
	configDir := packageTempDir(t)
	root := packageTempDir(t)
	writeDecisionGGUF(t, filepath.Join(root, "clef.gguf"), "clef")
	writeDecisionGGUF(t, filepath.Join(root, "granite.gguf"), "granite-switch")
	writeProxyTestConfig(t, configDir, "clef-kobold", `{"backend_mode":"kobold","model_param":"clef.gguf","decision_type":"clef"}`)
	service := newKoboldCookTestService(t, configDir, root)

	for _, components := range []string{
		`[{"kind":"text","source":"file","file_path":"` + filepath.ToSlash(filepath.Join(root, "clef.gguf")) + `"}]`,
		`[{"kind":"text","source":"config","model_id":"clef-kobold"}]`,
	} {
		recorder := previewCook(service, `{"id":"made","components":`+components+`}`)
		if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "kobold_decision_model_unsupported") {
			t.Fatalf("%s: status=%d body=%s, want kobold_decision_model_unsupported", components, recorder.Code, recorder.Body.String())
		}
	}

	granite := `[{"kind":"text","source":"file","file_path":"` + filepath.ToSlash(filepath.Join(root, "granite.gguf")) + `"}]`
	if recorder := previewCook(service, `{"id":"made","components":`+granite+`}`); recorder.Code != http.StatusOK {
		t.Fatalf("granite-switch under KoboldCpp: status=%d body=%s, want accepted", recorder.Code, recorder.Body.String())
	}
	llama := `{"id":"made","options":{"backend_mode":"llama_sdcpp"},"components":[{"kind":"text","source":"file","file_path":"` + filepath.ToSlash(filepath.Join(root, "clef.gguf")) + `"}]}`
	if recorder := previewCook(service, llama); strings.Contains(recorder.Body.String(), "kobold_decision_model_unsupported") {
		t.Fatalf("llama.cpp group refused as KoboldCpp: %s", recorder.Body.String())
	}
}

func TestSiteCookDoesNotReadDecisionTypeOutsideModelRoots(t *testing.T) {
	configDir := packageTempDir(t)
	root := packageTempDir(t)
	outside := packageTempDir(t)
	writeDecisionGGUF(t, filepath.Join(outside, "clef.gguf"), "clef")
	service := newKoboldCookTestService(t, configDir, root)

	body := `{"id":"made","components":[{"kind":"text","source":"file","file_path":"` + filepath.ToSlash(filepath.Join(outside, "clef.gguf")) + `"}]}`
	recorder := previewCook(service, body)

	if strings.Contains(recorder.Body.String(), "kobold_decision_model_unsupported") {
		t.Fatalf("decision type read from a file outside the model roots: %s", recorder.Body.String())
	}
}

func newKoboldCookTestService(t *testing.T, configDir string, root string) *Service {
	t.Helper()
	backendURL, err := url.Parse("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	return NewService(ServiceConfig{
		Backend:   &fakeBackend{url: backendURL, healthy: true},
		Catalog:   catalog.New(configDir),
		ConfigDir: configDir,
		FileRoots: []string{root},
		NodeID:    "node-a",
		Logger:    log.New(io.Discard, "", 0),
	})
}

func previewCook(service *Service, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/router/v1/site/cook/preview", strings.NewReader(body)))
	return recorder
}

func writeDecisionGGUF(t *testing.T, path string, decisionType string) {
	t.Helper()
	const architecture = "decider"
	var header bytes.Buffer
	writeLittleEndian(&header, uint32(0x46554747), uint32(3), uint64(0), uint64(2))
	writeGGUFString(&header, architecture+".decision.type", decisionType)
	writeGGUFString(&header, "general.architecture", architecture)
	if err := os.WriteFile(path, header.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeGGUFString(header *bytes.Buffer, key string, value string) {
	const ggufStringType = uint32(8)
	writeLittleEndian(header, uint64(len(key)))
	header.WriteString(key)
	writeLittleEndian(header, ggufStringType, uint64(len(value)))
	header.WriteString(value)
}

func writeLittleEndian(header *bytes.Buffer, values ...any) {
	for _, value := range values {
		_ = binary.Write(header, binary.LittleEndian, value)
	}
}
