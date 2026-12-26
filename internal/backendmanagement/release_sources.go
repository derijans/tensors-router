package backendmanagement

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease"
	"tensors-router/internal/config"
	"tensors-router/internal/hardware"
)

const (
	feedRequestTimeout  = time.Minute
	feedNameLength      = 12
	releaseLookupLimit  = 5 * time.Minute
	oneLookupAtATime    = 1
	freshReleaseListAge = time.Minute
)

var errLookupTooSlow = errors.New("the signed feed and GitHub did not answer in time")

type releaseSources struct {
	updates   config.UpdatesConfig
	directory backendinventory.Directory
	hardware  hardware.Source
	feed      *http.Client
	published *storedReleases
	turn      chan struct{}
}

func newReleaseSources(cfg Config, directory backendinventory.Directory, guarded *http.Client) *releaseSources {
	node := cfg.Hardware
	if node == nil {
		node = hardware.NewCache()
	}
	return &releaseSources{
		updates:   cfg.RouterStart.Updates,
		directory: directory,
		hardware:  node,
		feed:      &http.Client{Timeout: feedRequestTimeout},
		published: &storedReleases{github: backendrelease.NewGitHubReleases(guarded), inventory: cfg.Inventory, now: time.Now},
		turn:      make(chan struct{}, oneLookupAtATime),
	}
}

func (sources *releaseSources) enter(ctx context.Context) (lookup context.Context, leave func(), err error) {
	select {
	case sources.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, nil, context.Cause(ctx)
	}
	lookup, cancel := context.WithTimeoutCause(ctx, releaseLookupLimit, errLookupTooSlow)
	return lookup, func() {
		cancel()
		<-sources.turn
	}, nil
}

func (sources *releaseSources) node(ctx context.Context) backendrelease.Node {
	return backendrelease.NodeFromHardware(sources.hardware.Info(ctx))
}

func (sources *releaseSources) official(kind backendkind.Kind) backendrelease.OfficialSource {
	return backendrelease.OfficialSource{Kind: kind, Feed: sources, GitHub: sources.published}
}

func (sources *releaseSources) ReadManifest(ctx context.Context, backendID string, node backendrelease.Node) ([]byte, error) {
	if err := sources.updates.CheckSignedFeedAddress(); err != nil {
		return nil, err
	}
	root, err := backendrelease.ReadTrustedRoot(sources.updates.TUFRootPath)
	if err != nil {
		return nil, err
	}
	cache, err := sources.directory.SignedFeedCache(feedName(sources.updates.TUFRepositoryURL, root))
	if err != nil {
		return nil, err
	}
	feed := backendrelease.SignedFeed{MetadataURL: sources.updates.TUFRepositoryURL, TrustedRoot: root, Client: sources.feed, CacheDir: cache}
	return feed.ReadManifest(ctx, backendID, node)
}

func feedName(metadataURL string, trustedRoot []byte) string {
	identity := sha256.Sum256(append([]byte(metadataURL+"\n"), trustedRoot...))
	return hex.EncodeToString(identity[:])[:feedNameLength]
}
