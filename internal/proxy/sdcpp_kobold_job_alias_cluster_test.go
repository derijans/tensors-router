package proxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestClusterMasterKeepsTheNodeKoboldJobAlias(t *testing.T) {
	const nodeAlias = "kcpp-0123456789abcdef0123456789abcdef"
	var pollSeen atomic.Bool
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/router/v1/node/inference/sdcpp/v1/img_gen":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":"` + nodeAlias + `","kind":"img_gen","status":"completed","created":5,"poll_url":"/sdcpp/v1/jobs/` + nodeAlias + `"}`))
		case "/router/v1/node/inference/sdcpp/v1/jobs/" + nodeAlias:
			pollSeen.Store(true)
			_, _ = w.Write([]byte(`{"id":"` + nodeAlias + `","created":5,"status":"completed"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()

	service, _ := newTestServiceWithRegistry(t, newConflictingImageRegistry(t, remote.URL), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}), "secret")
	submit := httptest.NewRecorder()
	service.ServeHTTP(submit, modelJSONRequest("/sdcpp/v1/img_gen", `{"model":"same-2-dream","prompt":"cat"}`, "same-2-dream"))
	if submit.Code != http.StatusAccepted || !strings.Contains(submit.Body.String(), `"id":"`+nodeAlias+`"`) {
		t.Fatalf("master changed the node alias: status %d body %s", submit.Code, submit.Body.String())
	}
	poll := serveKoboldJobRequest(service, http.MethodGet, sdcppJobPath(nodeAlias))
	if poll.Code != http.StatusOK || !pollSeen.Load() {
		t.Fatalf("alias poll did not reach the node: status %d seen %t body %s", poll.Code, pollSeen.Load(), poll.Body.String())
	}
}
