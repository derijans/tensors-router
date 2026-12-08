package proxy

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

const llamaRealtimeConfig = `{"backend_mode":"llama_sdcpp","model_param":"lfm3-audio.gguf","mmproj":"lfm3-audio-mmproj.gguf","realtime":true}`

func TestLlamaRealtimeReachesTextRuntimeWithLocalModelID(t *testing.T) {
	upgraded := make(chan string, 1)
	textServer := httptest.NewServer(upgradingRealtimeBackend(t, upgraded))
	defer textServer.Close()
	voiceBackend := &fakeBackend{url: mustParseURL(t, "http://127.0.0.1:1"), healthy: true}
	service := newLlamaRealtimeTestService(t, llamaRealtimeConfig, &fakeBackend{url: mustParseURL(t, textServer.URL), healthy: true}, voiceBackend)
	routerServer := httptest.NewServer(service)
	defer routerServer.Close()

	connection, reader := openRealtimeSession(t, routerServer.URL, "lfm3-audio")
	defer connection.Close()
	select {
	case query := <-upgraded:
		if query != "lfm3-audio" {
			t.Fatalf("llama runtime received model=%q, want the local model ID", query)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("llama text runtime was not upgraded")
	}
	if users := runtimeUsers(defaultFamilyRuntime(t, service, readinessText)); users == 0 {
		t.Fatal("realtime session did not hold a lease on the llama text runtime")
	}
	if voiceBackend.reloads.Load() != 0 || voiceBackend.restarts.Load() != 0 {
		t.Fatal("realtime session started the voice runtime, but it must run in the text runtime")
	}
	assertRealtimeEcho(t, connection, reader)
}

func TestLlamaRealtimeRejectsConfigWithoutRealtime(t *testing.T) {
	var contacted atomic.Int64
	textServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contacted.Add(1)
	}))
	defer textServer.Close()
	textBackend := &fakeBackend{url: mustParseURL(t, textServer.URL), healthy: true}
	service := newLlamaRealtimeTestService(t, `{"backend_mode":"llama_sdcpp","model_param":"lfm3-audio.gguf","mmproj":"lfm3-audio-mmproj.gguf"}`, textBackend, textBackend)

	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, realtimeUpgradeRequest("/v1/realtime?model=lfm3-audio"))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s, want 404 for a llama config without realtime", recorder.Code, recorder.Body.String())
	}
	if contacted.Load() != 0 || textBackend.reloads.Load() != 0 || textBackend.restarts.Load() != 0 {
		t.Fatal("a backend was contacted before the realtime capability check")
	}
}

func TestRealtimeRequiresModelSelector(t *testing.T) {
	textBackend := &fakeBackend{url: mustParseURL(t, "http://127.0.0.1:1"), healthy: true}
	service := newLlamaRealtimeTestService(t, llamaRealtimeConfig, textBackend, textBackend)

	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, realtimeUpgradeRequest("/v1/realtime"))
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "streaming_model_selector_required") {
		t.Fatalf("status=%d body=%s, want 400 streaming_model_selector_required", recorder.Code, recorder.Body.String())
	}
}

func TestRemoteLlamaRealtimeUsesOnlyNodesAdvertisingRealtime(t *testing.T) {
	var reachedCurrentNode atomic.Int64
	currentNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/router/v1/node/inference/v1/realtime" || r.URL.Query().Get("model") != "lfm3-audio" || r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("unexpected remote realtime request %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		reachedCurrentNode.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer currentNode.Close()
	olderNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("node without realtime capability was chosen: %s", r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer olderNode.Close()
	registry := cluster.NewRegistry(cluster.RoleMaster, "master", "http://master.invalid")
	registerRemoteLlamaModel(t, registry, "slave-new", currentNode.URL, &catalog.VoiceCapabilities{Realtime: true})
	registerRemoteLlamaModel(t, registry, "slave-old", olderNode.URL, nil)
	service := NewService(ServiceConfig{
		BackendMode:   BackendModeLlamaSDCPP,
		Backend:       &fakeBackend{url: mustParseURL(t, "http://127.0.0.1:1"), healthy: false},
		Catalog:       catalog.New(t.TempDir()),
		Registry:      registry,
		ClusterRole:   cluster.RoleMaster,
		NodeID:        "master",
		ClusterToken:  "secret",
		ClusterClient: cluster.NewClient("secret", currentNode.URL, olderNode.URL),
		Logger:        log.New(io.Discard, "", 0),
	})
	defer service.Close(t.Context())

	for attempt := 0; attempt < 4; attempt++ {
		recorder := httptest.NewRecorder()
		service.ServeHTTP(recorder, realtimeUpgradeRequest("/v1/realtime?model=lfm3-audio"))
		if recorder.Code != http.StatusBadGateway {
			t.Fatalf("attempt %d: status=%d body=%s, want the remote node's refusal relayed as 502", attempt, recorder.Code, recorder.Body.String())
		}
	}
	if reachedCurrentNode.Load() != 4 {
		t.Fatalf("realtime-capable node received %d of 4 sessions", reachedCurrentNode.Load())
	}
}

func TestRealtimeOnlyVoiceIsNotSpeechToText(t *testing.T) {
	model := cluster.Model{BackendMode: BackendModeLlamaSDCPP, HasLLM: true, Capabilities: catalog.Capabilities{LLM: true, Voice: &catalog.VoiceCapabilities{Realtime: true}}}
	if clusterModelSupportsSTT(model) {
		t.Fatal("a realtime-only voice capability made the model a speech-to-text model")
	}
	if !clusterModelSupportsRealtime(model) {
		t.Fatal("a llama model advertising realtime was not accepted for realtime sessions")
	}
	model.BackendMode = BackendModeKobold
	if clusterModelSupportsRealtime(model) {
		t.Fatal("a kobold model was accepted for realtime sessions")
	}
}

func newLlamaRealtimeTestService(t *testing.T, config string, textBackend Backend, voiceBackend Backend) *Service {
	t.Helper()
	configDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(configDir, "lfm3-audio.kcpps"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	service := NewService(ServiceConfig{
		BackendMode: BackendModeLlamaSDCPP,
		BackendFamilies: map[string]BackendFamilyConfig{
			BackendModeLlamaSDCPP: {TextBackend: textBackend, TranscriptionBackend: voiceBackend},
		},
		Catalog:   catalog.New(configDir),
		ConfigDir: configDir,
		Logger:    log.New(io.Discard, "", 0),
	})
	t.Cleanup(func() { _ = service.Close(t.Context()) })
	return service
}

func registerRemoteLlamaModel(t *testing.T, registry *cluster.Registry, nodeID string, nodeURL string, voice *catalog.VoiceCapabilities) {
	t.Helper()
	model := cluster.Model{
		PublicID:     "lfm3-audio",
		LocalID:      "lfm3-audio",
		Filename:     "lfm3-audio.kcpps",
		NodeID:       nodeID,
		BackendMode:  BackendModeLlamaSDCPP,
		HasLLM:       true,
		Available:    true,
		Capabilities: catalog.Capabilities{LLM: true, Voice: voice},
	}
	if err := registry.UpdateNode(cluster.Snapshot{ProtocolVersion: cluster.ProtocolVersion, NodeID: nodeID, NodeURL: nodeURL, Models: []cluster.Model{model}}); err != nil {
		t.Fatal(err)
	}
}

func upgradingRealtimeBackend(t *testing.T, upgraded chan<- string) http.HandlerFunc {
	var once sync.Once
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/realtime" {
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"ready"}]}`))
			return
		}
		connection, buffer, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Errorf("backend hijack: %v", err)
			return
		}
		defer connection.Close()
		_, _ = buffer.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: accepted\r\n\r\n")
		_ = buffer.Flush()
		once.Do(func() { upgraded <- r.URL.Query().Get("model") })
		payload := make([]byte, 5)
		if _, err := io.ReadFull(connection, payload); err == nil {
			_, _ = connection.Write(payload)
		}
	}
}

func openRealtimeSession(t *testing.T, routerURL string, modelID string) (net.Conn, *bufio.Reader) {
	t.Helper()
	parsed, err := url.Parse(routerURL)
	if err != nil {
		t.Fatal(err)
	}
	connection, err := net.DialTimeout("tcp", parsed.Host, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := connection.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	request := fmt.Sprintf("GET /v1/realtime?model=%s HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: key\r\nSec-WebSocket-Version: 13\r\n\r\n", url.QueryEscape(modelID), parsed.Host)
	if _, err := io.WriteString(connection, request); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(connection)
	statusLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusLine, "101") {
		rest, _ := io.ReadAll(reader)
		t.Fatalf("unexpected upgrade response %q %s", statusLine, rest)
	}
	skipHeaderLines(t, reader)
	return connection, reader
}

func skipHeaderLines(t *testing.T, reader *bufio.Reader) {
	t.Helper()
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if line == "\r\n" {
			return
		}
	}
}

func assertRealtimeEcho(t *testing.T, connection net.Conn, reader *bufio.Reader) {
	t.Helper()
	if _, err := connection.Write([]byte("frame")); err != nil {
		t.Fatal(err)
	}
	echo := make([]byte, 5)
	if _, err := io.ReadFull(reader, echo); err != nil {
		t.Fatal(err)
	}
	if string(echo) != "frame" {
		t.Fatalf("unexpected echoed payload %q", echo)
	}
}

func realtimeUpgradeRequest(target string) *http.Request {
	request := httptest.NewRequest(http.MethodGet, target, nil)
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", "websocket")
	return request
}

func runtimeUsers(runtime *backendRuntime) int {
	runtime.state.mu.Lock()
	defer runtime.state.mu.Unlock()
	return runtime.state.users
}
