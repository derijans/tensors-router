package webui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type requestAtTheRouter struct {
	target        string
	authorization string
	body          string
}

func TestConversionRequestsReachTheRouterWithItsToken(t *testing.T) {
	var seen requestAtTheRouter
	router := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = requestAtTheRouter{r.Method + " " + r.URL.String(), r.Header.Get("Authorization"), string(body)}
		writeWebJSON(w, http.StatusOK, map[string]any{})
	}))
	t.Cleanup(router.Close)
	process := NewRouterProcess(RouterConfig{URL: router.URL}, t.TempDir())
	server := httptest.NewServer(NewServer(Config{Security: SecurityConfig{Profile: SecurityProfileTrustedLAN}, Router: RouterConfig{URL: router.URL, Token: "router-secret"}}, process, NewSessionManager("")))
	t.Cleanup(server.Close)

	for _, test := range []struct{ method, path, body string }{
		{http.MethodPost, "/preview", `{"node_id":"worker"}`},
		{http.MethodPost, "/drafts", `{"node_id":"worker"}`},
		{http.MethodPut, "/drafts/file?draft_id=0123&name=config.json&node_id=worker", `{"vocab_size":7}`},
		{http.MethodPost, "/apply", `{"node_id":"worker"}`},
		{http.MethodGet, "/waiting?node_id=worker", ""},
		{http.MethodPost, "/waiting/cancel", `{"node_id":"worker"}`},
	} {
		seen = requestAtTheRouter{}
		request, err := http.NewRequest(test.method, server.URL+"/api/vllm-conversions"+test.path, strings.NewReader(test.body))
		if err != nil {
			t.Fatal(err)
		}
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()

		want := requestAtTheRouter{test.method + " /router/v1/site/vllm-conversions" + test.path, "Bearer router-secret", test.body}
		if response.StatusCode != http.StatusOK || seen != want {
			t.Errorf("%s %s: status %d, the router saw %+v", test.method, test.path, response.StatusCode, seen)
		}
	}
}
