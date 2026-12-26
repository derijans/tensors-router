package backendrelease

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"tensors-router/internal/backendkind"
)

func resolveListedRelease(t *testing.T, server *httptest.Server, includePrereleases bool) ResolvedRelease {
	t.Helper()
	source := NewGitHubReleases(server.Client())
	source.apiBase = server.URL
	listing, err := source.List(context.Background(), testRepositoryURL, "")
	if err != nil {
		t.Fatal(err)
	}
	result, err := ResolveRelease(listing.Releases, ReleaseRequest{BackendID: backendkind.LlamaServer, AssetGlob: "*", IncludePrereleases: includePrereleases})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestResolverSelectsStableReleaseByDefault(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/repos/owner/repository/releases" {
			http.NotFound(writer, request)
			return
		}
		_, _ = writer.Write([]byte(`[
{"id": 1, "tag_name": "stable", "published_at": "2026-01-01T00:00:00Z", "assets": [{"name":"llama-linux-cpu.tar.gz"}]},
{"id": 2, "tag_name": "preview", "published_at": "2026-02-01T00:00:00Z", "prerelease": true, "assets": [{"name":"llama-linux-cpu.tar.gz"}]}
]`))
	}))
	defer server.Close()
	result := resolveListedRelease(t, server, false)
	if result.ID != "1" || result.Tag != "stable" {
		t.Fatalf("unexpected release %#v", result)
	}
}

func TestResolverIncludesPrereleaseWhenConfigured(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(`[
{"id": 1, "tag_name": "stable", "published_at": "2026-01-01T00:00:00Z", "assets": [{"name":"llama-linux-cpu.tar.gz"}]},
{"id": 2, "tag_name": "preview", "published_at": "2026-02-01T00:00:00Z", "prerelease": true, "assets": [{"name":"llama-linux-cpu.tar.gz"}]}
]`))
	}))
	defer server.Close()
	result := resolveListedRelease(t, server, true)
	if result.ID != "2" || result.Tag != "preview" {
		t.Fatalf("unexpected release %#v", result)
	}
}
