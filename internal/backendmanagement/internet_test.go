package backendmanagement

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"tensors-router/internal/backendarchive/archivetest"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease"
	"tensors-router/internal/backendrelease/feedtest"
	"tensors-router/internal/hardware"
)

const (
	feedAddress     = "https://feed.test/metadata"
	gitHubAPIHost   = "api.github.com"
	downloadAddress = "https://downloads.test/"
)

type internet struct {
	feed        *feedtest.Feed
	feedVersion int64
	address     *url.URL
	client      *http.Client

	mu             sync.Mutex
	releases       map[string][]publishedRelease
	files          map[string][]byte
	fileHeaders    map[string]http.Header
	gitHubAnswer   http.HandlerFunc
	gitHubRequests int
	downloads      []string
}

type publishedRelease struct {
	ID          int64            `json:"id"`
	Tag         string           `json:"tag_name"`
	PublishedAt time.Time        `json:"published_at"`
	Prerelease  bool             `json:"prerelease"`
	Assets      []publishedAsset `json:"assets"`
}

type publishedAsset struct {
	Name    string    `json:"name"`
	Address string    `json:"browser_download_url"`
	Digest  string    `json:"digest"`
	Size    int       `json:"size"`
	State   string    `json:"state"`
	Updated time.Time `json:"updated_at"`
}

func newInternet(t *testing.T) *internet {
	t.Helper()
	world := &internet{feed: feedtest.New(t), releases: map[string][]publishedRelease{}, files: map[string][]byte{}, fileHeaders: map[string]http.Header{}}
	server := httptest.NewTLSServer(world)
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	world.address, world.client = address, server.Client()
	world.client.Transport = reachingTestServer{address: address, transport: world.client.Transport}
	world.publishFeed(t)
	return world
}

type reachingTestServer struct {
	address   *url.URL
	transport http.RoundTripper
}

func (reaching reachingTestServer) RoundTrip(request *http.Request) (*http.Response, error) {
	redirected := request.Clone(request.Context())
	redirected.Host = request.URL.Host
	redirected.URL.Host = reaching.address.Host
	return reaching.transport.RoundTrip(redirected)
}

func (world *internet) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	switch request.Host {
	case "feed.test":
		world.feed.ServeHTTP(writer, request)
	case gitHubAPIHost:
		world.serveGitHub(writer, request)
	default:
		world.serveDownload(writer, request)
	}
}

func (world *internet) serveGitHub(writer http.ResponseWriter, request *http.Request) {
	world.mu.Lock()
	defer world.mu.Unlock()
	world.gitHubRequests++
	if world.gitHubAnswer != nil {
		world.gitHubAnswer(writer, request)
		return
	}
	repository, wantedID, _ := strings.Cut(strings.TrimPrefix(request.URL.Path, "/repos/"), "/releases")
	releases, exists := world.releases[repository]
	if !exists {
		http.NotFound(writer, request)
		return
	}
	var answer any = releases
	if wantedID = strings.Trim(wantedID, "/"); wantedID != "" {
		index := slices.IndexFunc(releases, func(release publishedRelease) bool {
			return strconv.FormatInt(release.ID, 10) == wantedID || "tags/"+release.Tag == wantedID
		})
		if index < 0 {
			http.NotFound(writer, request)
			return
		}
		answer = releases[index]
	}
	content, _ := json.Marshal(answer)
	digest := sha256.Sum256(content)
	etag := `W/"` + hex.EncodeToString(digest[:]) + `"`
	if request.Header.Get("If-None-Match") == etag {
		writer.WriteHeader(http.StatusNotModified)
		return
	}
	writer.Header().Set("ETag", etag)
	_, _ = writer.Write(content)
}

func (world *internet) serveDownload(writer http.ResponseWriter, request *http.Request) {
	name := path.Base(request.URL.Path)
	world.mu.Lock()
	content, exists := world.files[name]
	headers := world.fileHeaders[name]
	world.downloads = append(world.downloads, name)
	world.mu.Unlock()
	if !exists {
		http.NotFound(writer, request)
		return
	}
	for header, values := range headers {
		writer.Header()[header] = values
	}
	writer.Header().Set("Content-Length", strconv.Itoa(len(content)))
	_, _ = writer.Write(content)
}

func (world *internet) describeFile(name string, etag string, modifiedAt time.Time) {
	headers := http.Header{}
	if etag != "" {
		headers.Set("ETag", etag)
	}
	if !modifiedAt.IsZero() {
		headers.Set("Last-Modified", modifiedAt.UTC().Format(http.TimeFormat))
	}
	world.mu.Lock()
	defer world.mu.Unlock()
	world.fileHeaders[name] = headers
}

func (world *internet) republish(repository string, tag string, assets ...publishedAsset) {
	world.mu.Lock()
	defer world.mu.Unlock()
	for index := range world.releases[repository] {
		if world.releases[repository][index].Tag == tag {
			world.releases[repository][index].Assets = assets
		}
	}
}

func (world *internet) refuseGitHubUntil(reset time.Time) {
	world.gitHubAnswer = func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("X-RateLimit-Remaining", "0")
		writer.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		writer.WriteHeader(http.StatusForbidden)
	}
}

func (world *internet) store(name string, content []byte) publishedAsset {
	world.mu.Lock()
	defer world.mu.Unlock()
	world.files[name] = content
	return publishedAsset{Name: name, Address: downloadAddress + name, Digest: "sha256:" + hexDigest(content), Size: len(content), State: "uploaded"}
}

func (world *internet) publish(repository string, id int64, tag string, assets ...publishedAsset) publishedRelease {
	release := publishedRelease{ID: id, Tag: tag, PublishedAt: time.Date(2026, 12, 1, int(id%24), 0, 0, 0, time.UTC), Prerelease: true, Assets: assets}
	world.mu.Lock()
	defer world.mu.Unlock()
	world.releases[repository] = append([]publishedRelease{release}, world.releases[repository]...)
	return release
}

func (world *internet) publishFeed(t *testing.T, releases ...publishedRelease) {
	t.Helper()
	manifest := backendrelease.SignedManifest{Schema: 1, Repository: "https://github.com/" + officialLlama, PrereleaseChannel: true}
	for _, release := range releases {
		signed := backendrelease.SignedManifestRelease{ID: strconv.FormatInt(release.ID, 10), Tag: release.Tag, PublishedAt: release.PublishedAt, Prerelease: release.Prerelease}
		for _, asset := range release.Assets {
			signed.Payloads = append(signed.Payloads, backendrelease.SignedManifestPayload{Name: asset.Name, URL: asset.Address, Length: int64(asset.Size), SHA256: strings.TrimPrefix(asset.Digest, "sha256:")})
		}
		manifest.Releases = append(manifest.Releases, signed)
	}
	manifests := map[string][]byte{"upstreams/other/linux-amd64.json": []byte("{}")}
	if len(releases) > 0 {
		content, err := json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		manifests["upstreams/"+backendkind.LlamaServer+"/"+runtime.GOOS+"-"+runtime.GOARCH+".json"] = content
	}
	world.feedVersion++
	world.feed.Publish(t, feedtest.Publication{Version: world.feedVersion, Manifests: manifests})
}

const officialLlama = "ggml-org/llama.cpp"

func hexDigest(content []byte) string {
	digest := sha256.Sum256(content)
	return hex.EncodeToString(digest[:])
}

func hashesOf(assets ...publishedAsset) []string {
	hashes := make([]string, len(assets))
	for index, asset := range assets {
		hashes[index] = strings.TrimPrefix(asset.Digest, "sha256:")
	}
	return hashes
}

type manualClock struct{ now time.Time }

func (clock *manualClock) advance(duration time.Duration) { clock.now = clock.now.Add(duration) }

func newNodeOnline(t *testing.T, world *internet, info hardware.Info) (*node, *manualClock) {
	t.Helper()
	directory := t.TempDir()
	file := nodeConfig(directory)
	file.Updates.TUFRepositoryURL = feedAddress
	file.Updates.TUFRootPath = filepath.Join(directory, "root.json")
	if err := os.WriteFile(file.Updates.TUFRootPath, world.feed.Root, 0o600); err != nil {
		t.Fatal(err)
	}
	started := newNodeWithConfig(t, directory, file)
	started.connectTo(world, info)
	clock := &manualClock{now: time.Now().UTC().Truncate(time.Millisecond)}
	started.manager.now = func() time.Time { return clock.now }
	started.manager.releases.published.now = started.manager.now
	started.enable(t)
	return started, clock
}

func (node *node) connectTo(world *internet, info hardware.Info) {
	node.manager.releases.hardware = hardware.NewStatic(info)
	node.manager.releases.feed = world.client
	node.manager.releases.published.github = backendrelease.NewGitHubReleases(world.client)
	node.manager.downloads.client = world.client
}

func nvidiaNode() hardware.Info {
	return hardware.Info{GPUBackend: hardware.GPUBackendCUDA, CUDAVersion: "13.1"}
}

func llamaAsset(t *testing.T, variant string, version string) string {
	t.Helper()
	system, supported := map[string]string{"windows": "win", "linux": "ubuntu"}[runtime.GOOS]
	architecture, known := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	if !supported || !known {
		t.Skipf("the test releases have no builds for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	return "llama-" + version + "-bin-" + system + "-" + variant + "-" + architecture + ".zip"
}

func (world *internet) storeLlamaBuild(t *testing.T, variant string, version string, extra ...archivetest.Entry) publishedAsset {
	t.Helper()
	program := archivetest.Entry{Name: "llama-server" + programSuffix(), Content: string(fakeServerProgram(t))}
	return world.store(llamaAsset(t, variant, version), archivetest.Zip(t, append([]archivetest.Entry{program}, extra...)...))
}

func (world *internet) storeCUDARuntime(t *testing.T, version string, entries ...archivetest.Entry) publishedAsset {
	t.Helper()
	return world.store("cudart-"+llamaAsset(t, "cuda-12.4", version), archivetest.Zip(t, entries...))
}
