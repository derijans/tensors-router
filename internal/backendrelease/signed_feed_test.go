package backendrelease

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease/feedtest"
)

var feedNode = Node{OS: "windows", Architecture: "amd64"}

func otherPlatformOnly(version int64) feedtest.Publication {
	return feedtest.Publication{Version: version, Manifests: map[string][]byte{"upstreams/llama-server/linux-amd64.json": []byte("{}")}}
}

func readerOf(t *testing.T, feed *feedtest.Feed, server *httptest.Server) SignedFeed {
	t.Helper()
	return SignedFeed{MetadataURL: server.URL + "/metadata", TrustedRoot: feed.Root, Client: server.Client(), CacheDir: t.TempDir()}
}

func TestOnlyAVerifiedFeedSaysThatAPlatformIsMissing(t *testing.T) {
	withManifest := func(change func(*feedtest.Publication)) feedtest.Publication {
		publication := otherPlatformOnly(1)
		change(&publication)
		return publication
	}
	tests := []struct {
		name        string
		publication feedtest.Publication
		offline     bool
		absent      bool
	}{
		{name: "verified", publication: otherPlatformOnly(1), absent: true},
		{name: "expired", publication: withManifest(func(publication *feedtest.Publication) { publication.Expired = true })},
		{name: "wrongly signed", publication: withManifest(func(publication *feedtest.Publication) { publication.WronglySigned = true })},
		{name: "list of platforms withheld", publication: withManifest(func(publication *feedtest.Publication) { publication.WithoutDelegation = true })},
		{name: "unreachable", publication: otherPlatformOnly(1), offline: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			feed := feedtest.New(t)
			feed.Publish(t, test.publication)
			if test.offline {
				feed.TakeOffline()
			}
			reader := readerOf(t, feed, feed.Serve(t))
			_, readErr := reader.ReadManifest(t.Context(), backendkind.LlamaServer, feedNode)
			_, _, fetchErr := reader.FetchManifest(t.Context(), backendkind.LlamaServer, feedNode)
			for _, err := range []error{readErr, fetchErr} {
				if err == nil || errors.Is(err, ErrPlatformNotInFeed) != test.absent {
					t.Fatalf("error %v, want a missing platform: %t", err, test.absent)
				}
			}
		})
	}
}

func TestAnOlderFeedIsRefusedAfterANewerOneWasOnlyRead(t *testing.T) {
	feed := feedtest.New(t)
	reader := readerOf(t, feed, feed.Serve(t))
	for _, step := range []struct {
		version  int64
		accepted bool
	}{{5, true}, {4, false}, {5, true}, {6, true}, {5, false}} {
		feed.Publish(t, otherPlatformOnly(step.version))
		_, err := reader.ReadManifest(t.Context(), backendkind.LlamaServer, feedNode)
		if errors.Is(err, ErrPlatformNotInFeed) != step.accepted {
			t.Fatalf("feed version %d: %v, want accepted: %t", step.version, err, step.accepted)
		}
	}
	left, err := filepath.Glob(filepath.Join(reader.CacheDir, stagingPattern))
	if err != nil || len(left) != 0 {
		t.Fatalf("staging folders left: %v (%v)", left, err)
	}
}

func TestAStagingFolderOfAnInterruptedReadIsRemoved(t *testing.T) {
	feed := feedtest.New(t)
	feed.Publish(t, otherPlatformOnly(1))
	reader := readerOf(t, feed, feed.Serve(t))
	abandoned := filepath.Join(reader.CacheDir, ".refresh-1234")
	if err := os.MkdirAll(filepath.Join(abandoned, "metadata"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, _ = reader.ReadManifest(t.Context(), backendkind.LlamaServer, feedNode)
	if _, err := os.Stat(abandoned); !os.IsNotExist(err) {
		t.Fatalf("the abandoned folder is still there: %v", err)
	}
}

func TestFeedErrorsDoNotRepeatRedirectParameters(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, "https://127.0.0.1:1/timestamp.json?signature=secret", http.StatusFound)
	}))
	defer server.Close()
	_, err := readerOf(t, feedtest.New(t), server).ReadManifest(t.Context(), backendkind.LlamaServer, feedNode)
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("got %v", err)
	}
}
