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

func TestATaggedReleaseIsFetchedOnceWhileItStaysTheSame(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.URL.Path != "/repos/owner/repository/releases/tags/rolling":
			http.NotFound(writer, request)
		case request.Header.Get("If-None-Match") == `"one"`:
			writer.WriteHeader(http.StatusNotModified)
		default:
			writer.Header().Set("ETag", `"one"`)
			_, _ = writer.Write([]byte(`{"id": 7, "tag_name": "rolling", "prerelease": true, "published_at": "2026-03-31T00:00:00Z", "assets": [{"name":"koboldcpp-linux-x64-rocm", "size": 3, "updated_at": "2026-12-23T13:29:23Z"}]}`))
		}
	}))
	defer server.Close()
	source := NewGitHubReleases(server.Client())
	source.apiBase = server.URL
	listing, err := source.Tagged(t.Context(), testRepositoryURL, "rolling", "")
	if err != nil || len(listing.Releases) != 1 || listing.Releases[0].Assets[0].UpdatedAt.Day() != 23 || listing.ETag != `"one"` {
		t.Fatalf("listing = %+v (%v)", listing, err)
	}
	if again, err := source.Tagged(t.Context(), testRepositoryURL, "rolling", listing.ETag); err != nil || !again.NotModified {
		t.Fatalf("asked again = %+v (%v)", again, err)
	}
	if missing, err := source.Tagged(t.Context(), testRepositoryURL, "gone", ""); err != nil || len(missing.Releases) != 0 {
		t.Fatalf("a missing release = %+v (%v)", missing, err)
	}
}

func TestLinksToReleaseFilesAreRecognized(t *testing.T) {
	linked, recognized := ParseGitHubReleaseFile("https://github.com/LostRuins/koboldcpp/releases/download/rocm-rolling/koboldcpp-linux-x64-rocm")
	if !recognized || linked.Repository.URL() != "https://github.com/LostRuins/koboldcpp" || linked.Tag != "rocm-rolling" || linked.FileName != "koboldcpp-linux-x64-rocm" {
		t.Fatalf("got %+v, %t", linked, recognized)
	}
	for _, other := range []string{
		"https://github.com/LostRuins/koboldcpp/releases/latest/download/koboldcpp.exe",
		"https://github.com/LostRuins/koboldcpp/releases/tag/rolling",
		"https://example.com/LostRuins/koboldcpp/releases/download/rolling/koboldcpp.exe",
		"",
	} {
		if linked, recognized := ParseGitHubReleaseFile(other); recognized {
			t.Errorf("%q was read as %+v", other, linked)
		}
	}
}
