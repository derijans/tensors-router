package feedtest

import (
	"crypto"
	"crypto/ed25519"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	tufmetadata "github.com/theupdateframework/go-tuf/v2/metadata"
)

const (
	delegatedRole     = "upstream-targets"
	delegatedPaths    = "upstreams/*/*"
	metadataDirectory = "/metadata/"
	targetsDirectory  = "/targets/"
)

type Publication struct {
	Version           int64
	Manifests         map[string][]byte
	Expired           bool
	WronglySigned     bool
	WithoutDelegation bool
}

type Feed struct {
	Root []byte

	rootKey, targetsKey, delegatedKey, snapshotKey, timestampKey ed25519.PrivateKey

	mu    sync.Mutex
	files map[string][]byte
}

func New(t *testing.T) *Feed {
	t.Helper()
	feed := &Feed{rootKey: newKey(t), targetsKey: newKey(t), delegatedKey: newKey(t), snapshotKey: newKey(t), timestampKey: newKey(t)}
	root := tufmetadata.Root(time.Now().UTC().AddDate(1, 0, 0))
	root.Signed.ConsistentSnapshot = false
	for role, key := range map[string]ed25519.PrivateKey{"root": feed.rootKey, "targets": feed.targetsKey, "snapshot": feed.snapshotKey, "timestamp": feed.timestampKey} {
		require(t, root.Signed.AddKey(publicKey(t, key), role))
	}
	feed.Root = signed(t, root, feed.rootKey)
	return feed
}

func (feed *Feed) Serve(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(feed)
	t.Cleanup(server.Close)
	return server
}

func (feed *Feed) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	feed.mu.Lock()
	content, exists := feed.files[request.URL.Path]
	feed.mu.Unlock()
	if !exists {
		http.NotFound(writer, request)
		return
	}
	_, _ = writer.Write(content)
}

func (feed *Feed) Publish(t *testing.T, publication Publication) {
	t.Helper()
	files := map[string][]byte{}
	delegated := tufmetadata.Targets(time.Now().UTC().Add(time.Hour))
	delegated.Signed.Version = publication.Version
	for path, content := range publication.Manifests {
		info, err := tufmetadata.TargetFile().FromBytes(path, content, "sha256")
		require(t, err)
		delegated.Signed.Targets[path] = info
		files[targetsDirectory+path] = content
	}
	delegatedContent := signed(t, delegated, feed.delegatedKey)

	delegatedPublicKey := publicKey(t, feed.delegatedKey)
	delegatedKeyID, err := delegatedPublicKey.ID()
	require(t, err)
	targets := tufmetadata.Targets(time.Now().UTC().Add(time.Hour))
	targets.Signed.Delegations = &tufmetadata.Delegations{
		Keys:  map[string]*tufmetadata.Key{delegatedKeyID: delegatedPublicKey},
		Roles: []tufmetadata.DelegatedRole{{Name: delegatedRole, KeyIDs: []string{delegatedKeyID}, Threshold: 1, Terminating: true, Paths: []string{delegatedPaths}}},
	}
	targetsContent := signed(t, targets, feed.targetsKey)

	snapshot := tufmetadata.Snapshot(time.Now().UTC().Add(time.Hour))
	snapshot.Signed.Version = publication.Version
	snapshot.Signed.Meta["targets.json"] = describe(1, targetsContent)
	snapshot.Signed.Meta[delegatedRole+".json"] = describe(publication.Version, delegatedContent)
	snapshotContent := signed(t, snapshot, feed.snapshotKey)

	expires := time.Now().UTC().Add(time.Hour)
	if publication.Expired {
		expires = time.Now().UTC().Add(-time.Hour)
	}
	timestampKey := feed.timestampKey
	if publication.WronglySigned {
		timestampKey = newKey(t)
	}
	timestamp := tufmetadata.Timestamp(expires)
	timestamp.Signed.Version = publication.Version
	timestamp.Signed.Meta["snapshot.json"] = describe(publication.Version, snapshotContent)

	files[metadataDirectory+"timestamp.json"] = signed(t, timestamp, timestampKey)
	files[metadataDirectory+"snapshot.json"] = snapshotContent
	files[metadataDirectory+"targets.json"] = targetsContent
	if !publication.WithoutDelegation {
		files[metadataDirectory+delegatedRole+".json"] = delegatedContent
	}
	feed.mu.Lock()
	defer feed.mu.Unlock()
	feed.files = files
}

func (feed *Feed) TakeOffline() {
	feed.mu.Lock()
	defer feed.mu.Unlock()
	feed.files = nil
}

func newKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, key, err := ed25519.GenerateKey(nil)
	require(t, err)
	return key
}

func publicKey(t *testing.T, key ed25519.PrivateKey) *tufmetadata.Key {
	t.Helper()
	public, err := tufmetadata.KeyFromPublicKey(key.Public())
	require(t, err)
	return public
}

func describe(version int64, content []byte) *tufmetadata.MetaFiles {
	digest := sha256.Sum256(content)
	return &tufmetadata.MetaFiles{Version: version, Length: int64(len(content)), Hashes: tufmetadata.Hashes{"sha256": digest[:]}}
}

func signed[T tufmetadata.Roles](t *testing.T, metadata *tufmetadata.Metadata[T], key ed25519.PrivateKey) []byte {
	t.Helper()
	signer, err := signature.LoadSigner(key, crypto.Hash(0))
	require(t, err)
	_, err = metadata.Sign(signer)
	require(t, err)
	content, err := metadata.ToBytes(true)
	require(t, err)
	return content
}

func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
