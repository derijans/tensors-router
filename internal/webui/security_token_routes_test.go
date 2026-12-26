package webui

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAnAnonymousVisitorGetsNoRouterTokenForTheTokensOfTheRouter(t *testing.T) {
	var path, authorization string
	router := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, authorization = r.URL.Path, r.Header.Get("Authorization")
		writeWebJSON(w, http.StatusOK, map[string]any{})
	}))
	t.Cleanup(router.Close)
	process := NewRouterProcess(RouterConfig{URL: router.URL}, t.TempDir())
	server := NewServer(Config{Security: SecurityConfig{Profile: SecurityProfileTrustedLAN}, Router: RouterConfig{URL: router.URL, Token: "router-secret"}}, process, NewSessionManager(""))
	const lent = "Bearer router-secret"
	for _, test := range []struct{ method, path, upstream, authorization string }{
		{http.MethodPost, "/api/security/tokens", "/router/v1/site/security/tokens", ""},
		{http.MethodPost, "/api/security/%74okens", "/router/v1/site/security/tokens", ""},
		{http.MethodPost, "/api/security/%2574okens", "/router/v1/site/security/%74okens", lent},
		{http.MethodDelete, "/api/security/tokens/id", "/router/v1/site/security/tokens/id", ""},
		{http.MethodDelete, "/api/security/tokens//id", "/router/v1/site/security/tokens//id", ""},
		{http.MethodGet, "/api/security/tokens/id/secret", "/router/v1/site/security/tokens/id/secret", ""},
		{http.MethodPost, "/api/security/nodes/worker/tokens", "/router/v1/site/security/nodes/worker/tokens", ""},
		{http.MethodDelete, "/api/security/nodes/worker/tokens/id", "/router/v1/site/security/nodes/worker/tokens/id", ""},
		{http.MethodGet, "/api/security/tokens", "/router/v1/site/security/tokens", lent},
		{http.MethodGet, "/api/security/nodes/tokens/summary", "/router/v1/site/security/nodes/tokens/summary", lent},
	} {
		path, authorization = "", ""
		server.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(test.method, test.path, nil))
		if path != test.upstream || authorization != test.authorization {
			t.Errorf("%s %s reached the router as %s with %q", test.method, test.path, path, authorization)
		}
	}
}
