package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"tensors-router/internal/openai"
)

func TestTheMasterForwardsOnlyBackendRuntimeRoutes(t *testing.T) {
	t.Parallel()
	var reached atomic.Int32
	slave := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		t.Errorf("the node received %s %s", r.Method, r.URL)
	}))
	t.Cleanup(slave.Close)
	admin := startRuntimesMaster(t, "worker", slave.URL).as(t, testAdminToken).onNode("worker")
	for _, attempt := range []struct{ method, path string }{
		{http.MethodPost, "/../../node/unload"},
		{http.MethodPost, "/llama-server/../../security/tokens"},
		{http.MethodPost, "/llama-server%2F..%2F..%2Fsecurity%2Ftokens"},
		{http.MethodPost, "/%2e%2e/security/tokens"},
		{http.MethodPost, "/vllm/activate"},
		{http.MethodPut, "/vllm/upload?filename=vllm"},
		{http.MethodPut, "/vllm%2F..%2Fllama-server/upload?filename=llama-server"},
		{http.MethodPost, "/LLAMA-SERVER/activate"},
		{http.MethodPost, "/llama-server/activate/"},
		{http.MethodPost, "/llama-server/unknown"},
		{http.MethodPut, "/llama-server/activate"},
		{http.MethodDelete, "/llama-server/installations/../files"},
		{http.MethodDelete, "/llama-server/installations/%2e%2e%2f%2e%2e/files"},
		{http.MethodDelete, "/llama-server/installations/0123ABCD/files"},
		{http.MethodDelete, "/llama-server/installations/0123abcd%3Fnode_id=x/files"},
		{http.MethodDelete, "/llama-server/installations/0123abcd/files/files"},
	} {
		admin.call(attempt.method, attempt.path, "{}").expect(t, http.StatusNotFound, "not_found")
		admin.onNode("master").call(attempt.method, attempt.path, "{}").expect(t, http.StatusNotFound, "not_found")
	}
	admin.onNode("unknown").call(http.MethodGet, "", "").expect(t, http.StatusNotFound, "node_not_found")
	admin.onNode("..%2Fworker").call(http.MethodGet, "", "").expect(t, http.StatusNotFound, "node_not_found")
	if reached.Load() != 0 {
		t.Fatalf("%d requests reached the node", reached.Load())
	}
}

func TestOnlyTheNamedParametersReachTheNode(t *testing.T) {
	t.Parallel()
	seen := make(chan string, 1)
	slave := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.URL.String() + " " + r.Header.Get("Authorization") + r.Header.Get("X-Extra")
		openai.WriteJSON(w, http.StatusOK, map[string]any{})
	}))
	t.Cleanup(slave.Close)
	admin := startRuntimesMaster(t, "worker", slave.URL).as(t, testAdminToken).onNode("worker")
	admin.headers["X-Extra"] = "extra"
	admin.call(http.MethodGet, "/llama-server/events?limit=5&token=secret", "")
	if want := "/router/v1/node/backend-runtimes/llama-server/events?limit=5 Bearer " + testClusterToken; <-seen != want {
		t.Fatalf("the node saw something else than %q", want)
	}
}

func TestNodesThatCannotAnswerAreExplained(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		node      http.HandlerFunc
		status    int
		errorType string
	}{
		"older router": {func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > 8<<20 {
				openai.WriteError(w, http.StatusRequestEntityTooLarge, "request_too_large", "request body exceeds the configured streaming limit")
				return
			}
			openai.WriteEndpointNotFound(w)
		}, http.StatusNotImplemented, "node_update_required"},
		"other cluster token": {func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}, http.StatusBadGateway, "node_refused_cluster_token"},
		"redirect": {func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://127.0.0.1:1/", http.StatusTemporaryRedirect)
		}, http.StatusBadGateway, ""},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			slave := httptest.NewServer(test.node)
			t.Cleanup(slave.Close)
			admin := startRuntimesMaster(t, "worker", slave.URL).as(t, testAdminToken).onNode("worker")
			for _, refused := range []answer{
				admin.call(http.MethodGet, "", ""),
				admin.call(http.MethodPost, "/llama-server/check", ""),
				admin.upload("filename=llama-server", strings.NewReader(strings.Repeat("x", 9<<20)), 9<<20),
			} {
				if test.errorType != "" {
					refused.expect(t, test.status, test.errorType)
				} else if refused.status != test.status {
					t.Fatalf("status = %d, body = %s", refused.status, refused.body)
				}
			}
		})
	}
	t.Run("unreachable", func(t *testing.T) {
		t.Parallel()
		admin := startRuntimesMaster(t, "worker", "http://127.0.0.1:1").as(t, testAdminToken).onNode("worker")
		admin.call(http.MethodGet, "", "").expect(t, http.StatusBadGateway, "node_unreachable")
	})
}
