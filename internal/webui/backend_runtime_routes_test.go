package webui

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBackendRuntimeRequestsReachTheRouterWithoutTheCallerHeader(t *testing.T) {
	var seen *http.Request
	router := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r
		writeWebJSON(w, http.StatusOK, map[string]any{})
	}))
	t.Cleanup(router.Close)
	process := NewRouterProcess(RouterConfig{URL: router.URL}, t.TempDir())
	server := NewServer(Config{Security: SecurityConfig{Profile: SecurityProfileTrustedLAN}, Router: RouterConfig{URL: router.URL, Token: "router-secret"}}, process, NewSessionManager(""))
	for _, test := range []struct{ method, path, upstream, typedToken, authorization string }{
		{http.MethodGet, "/api/backend-runtimes?node_id=worker", "/router/v1/site/backend-runtimes?node_id=worker", "", ""},
		{http.MethodPost, "/api/backend-runtimes/settings", "/router/v1/site/backend-runtimes/settings", "typed", "Bearer typed"},
		{http.MethodDelete, "/api/backend-runtimes/llama-server/installations/0123abcd/files", "/router/v1/site/backend-runtimes/llama-server/installations/0123abcd/files", " typed ", "Bearer typed"},
		{http.MethodPost, "/api/backend-runtimes/x%3Fnode_id=other", "/router/v1/site/backend-runtimes/x%3Fnode_id=other", "typed", "Bearer typed"},
	} {
		request := httptest.NewRequest(test.method, test.path, nil)
		if test.typedToken != "" {
			request.Header.Set(callerAdminTokenHeader, test.typedToken)
		}
		server.ServeHTTP(httptest.NewRecorder(), request)
		if seen == nil || seen.URL.String() != test.upstream || seen.Header.Get("Authorization") != test.authorization || seen.Header.Get(callerAdminTokenHeader) != "" {
			t.Errorf("%s %s reached the router as %+v", test.method, test.path, seen)
		}
		seen = nil
	}
}

func TestTheAdminTokenOfTheCallerIsNotForwardedToBackends(t *testing.T) {
	forwarded := http.Header{}
	copyRouterWebUIHeaders(forwarded, http.Header{callerAdminTokenHeader: {"typed"}, "X-Other": {"kept"}})
	if forwarded.Get(callerAdminTokenHeader) != "" || forwarded.Get("X-Other") != "kept" {
		t.Fatalf("forwarded = %v", forwarded)
	}
}
