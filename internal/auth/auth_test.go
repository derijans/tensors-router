package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuardAllowsLanWithoutBearer(t *testing.T) {
	guard, err := NewGuard([]string{"192.168.0.0/16"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "192.168.1.50:1234"

	guard.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("unexpected status %d", recorder.Code)
	}
}

func TestGuardRejectsOutsideCIDR(t *testing.T) {
	guard, err := NewGuard([]string{"192.168.0.0/16"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "203.0.113.10:1234"

	guard.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("unexpected status %d", recorder.Code)
	}
}

func TestGuardRequiresBearerWhenConfigured(t *testing.T) {
	guard, err := NewGuard([]string{"127.0.0.0/8"}, []string{"secret"})
	if err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "127.0.0.1:1234"

	guard.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unexpected status %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	request.Header.Set("Authorization", "Bearer secret")
	guard.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("unexpected status %d", recorder.Code)
	}
}

func TestPolicySeparatesInferenceAdminAndClusterCredentials(t *testing.T) {
	policy, err := NewPolicy(PolicyConfig{
		AllowedCIDRs:  []string{"127.0.0.0/8"},
		Profile:       ProfileSecure,
		InferenceKeys: []string{"inference"},
		AdminKeys:     []string{"admin"},
		ClusterToken:  "cluster",
	})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path   string
		token  string
		status int
	}{
		{"/v1/models", "inference", http.StatusNoContent},
		{"/v1/models", "admin", http.StatusUnauthorized},
		{"/router/v1/load", "admin", http.StatusNoContent},
		{"/router/v1/load", "inference", http.StatusUnauthorized},
		{"/router/v1/models", "admin", http.StatusNoContent},
		{"/router/v1/models", "inference", http.StatusUnauthorized},
		{"/router/v1/vllm/health", "admin", http.StatusNoContent},
		{"/router/v1/vllm/health", "inference", http.StatusUnauthorized},
		{"/router/v1/site/vllm-conversions/apply", "admin", http.StatusNoContent},
		{"/router/v1/site/vllm-conversions/apply", "inference", http.StatusUnauthorized},
		{"/router/v1/site/vllm-conversions/drafts/file", "", http.StatusUnauthorized},
		{"/router/v1/node/site/vllm-conversions/apply", "cluster", http.StatusNoContent},
		{"/router/v1/node/site/vllm-conversions/apply", "admin", http.StatusUnauthorized},
		{"/router/v1/node/models", "cluster", http.StatusNoContent},
		{"/router/v1/node/models", "admin", http.StatusUnauthorized},
		{"/v1/models", "cluster", http.StatusUnauthorized},
	}
	for _, testCase := range cases {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, testCase.path, nil)
		request.RemoteAddr = "127.0.0.1:1234"
		request.Header.Set("Authorization", "Bearer "+testCase.token)
		policy.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})).ServeHTTP(recorder, request)
		if recorder.Code != testCase.status {
			t.Fatalf("path %s token %s: got %d want %d", testCase.path, testCase.token, recorder.Code, testCase.status)
		}
	}
}

func TestVLLMServingSurfaceRequiresInferenceCredentials(t *testing.T) {
	policy, err := NewPolicy(PolicyConfig{
		AllowedCIDRs:  []string{"127.0.0.0/8"},
		Profile:       ProfileSecure,
		InferenceKeys: []string{"inference"},
		AdminKeys:     []string{"admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{
		"/v1/completions", "/v1/chat/completions", "/v1/chat/completions/batch", "/v1/responses", "/v1/responses/input_tokens",
		"/v1/responses/response-id", "/v1/responses/response-id/cancel", "/v1/embeddings", "/v1/audio/transcriptions",
		"/v1/audio/translations", "/v1/realtime", "/v1/messages", "/v1/messages/count_tokens", "/v2/embed", "/rerank",
		"/v1/rerank", "/v2/rerank", "/classify", "/score", "/v1/score", "/pooling", "/generative_scoring", "/invocations",
		"/tokenize", "/detokenize",
	}
	for _, path := range paths {
		for _, token := range []string{"", "admin", "inference"} {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, path, nil)
			request.RemoteAddr = "127.0.0.1:1234"
			if token != "" {
				request.Header.Set("Authorization", "Bearer "+token)
			}
			policy.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})).ServeHTTP(recorder, request)
			want := http.StatusUnauthorized
			if token == "inference" {
				want = http.StatusNoContent
			}
			if recorder.Code != want {
				t.Fatalf("path %s token %q: got %d want %d", path, token, recorder.Code, want)
			}
		}
	}
}

func TestVLLMOperationalSurfaceRequiresAdminCredentials(t *testing.T) {
	policy, err := NewPolicy(PolicyConfig{
		AllowedCIDRs:  []string{"127.0.0.0/8"},
		Profile:       ProfileSecure,
		InferenceKeys: []string{"inference"},
		AdminKeys:     []string{"admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{
		"/router/v1/vllm/health", "/router/v1/vllm/version", "/router/v1/vllm/load", "/router/v1/vllm/metrics",
		"/router/v1/vllm/tokenizer-info", "/router/v1/vllm/lora/load", "/router/v1/vllm/lora/unload",
		"/router/v1/vllm/eep/scale", "/router/v1/vllm/eep/status",
	}
	for _, path := range paths {
		for _, token := range []string{"", "inference", "admin"} {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, path, nil)
			request.RemoteAddr = "127.0.0.1:1234"
			if token != "" {
				request.Header.Set("Authorization", "Bearer "+token)
			}
			policy.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})).ServeHTTP(recorder, request)
			want := http.StatusUnauthorized
			if token == "admin" {
				want = http.StatusNoContent
			}
			if recorder.Code != want {
				t.Fatalf("path %s token %q: got %d want %d", path, token, recorder.Code, want)
			}
		}
	}
}

func TestTrustedLANSkipsPublicAuthButRequiresClusterToken(t *testing.T) {
	policy, err := NewPolicy(PolicyConfig{
		AllowedCIDRs: []string{"127.0.0.0/8"},
		Profile:      ProfileTrustedLAN,
		ClusterToken: "cluster",
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := policy.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	publicRecorder := httptest.NewRecorder()
	publicRequest := httptest.NewRequest(http.MethodPost, "/router/v1/shutdown", nil)
	publicRequest.RemoteAddr = "127.0.0.1:1234"
	handler.ServeHTTP(publicRecorder, publicRequest)
	if publicRecorder.Code != http.StatusNoContent {
		t.Fatalf("trusted LAN public route status %d", publicRecorder.Code)
	}
	clusterRecorder := httptest.NewRecorder()
	clusterRequest := httptest.NewRequest(http.MethodGet, "/router/v1/node/models", nil)
	clusterRequest.RemoteAddr = "127.0.0.1:1234"
	handler.ServeHTTP(clusterRecorder, clusterRequest)
	if clusterRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("trusted LAN cluster route status %d", clusterRecorder.Code)
	}
}

func TestPolicyUsesOllamaErrorContractForAccessFailures(t *testing.T) {
	policy, err := NewPolicy(PolicyConfig{
		AllowedCIDRs:  []string{"127.0.0.0/8"},
		Profile:       ProfileSecure,
		InferenceKeys: []string{"inference"},
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := policy.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	testCases := []struct {
		name       string
		remoteAddr string
		status     int
		message    string
	}{
		{name: "unauthorized", remoteAddr: "127.0.0.1:1234", status: http.StatusUnauthorized, message: "unauthorized"},
		{name: "forbidden", remoteAddr: "203.0.113.10:1234", status: http.StatusForbidden, message: "forbidden"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/api/generate", nil)
			request.RemoteAddr = testCase.remoteAddr
			handler.ServeHTTP(recorder, request)
			if recorder.Code != testCase.status {
				t.Fatalf("status=%d want=%d", recorder.Code, testCase.status)
			}
			if recorder.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("unexpected content type %q", recorder.Header().Get("Content-Type"))
			}
			wantBody := `{"error":"` + testCase.message + `"}`
			if strings.TrimSpace(recorder.Body.String()) != wantBody {
				t.Fatalf("body=%s want=%s", recorder.Body.String(), wantBody)
			}
		})
	}
}
