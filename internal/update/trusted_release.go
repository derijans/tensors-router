package update

import (
	"context"
	"path/filepath"
	"strings"

	"tensors-router/internal/backendrelease"
	"tensors-router/internal/hardware"
)

func (manager *Manager) prepareTrustedRelease(ctx context.Context, target downloadTarget, info hardware.Info) (backendrelease.ResolvedRelease, *backendrelease.StagedTrust, error) {
	root, err := backendrelease.ReadTrustedRoot(manager.config.Updates.TUFRootPath)
	if err != nil {
		return backendrelease.ResolvedRelease{}, nil, err
	}
	if err := validatePayloadURL(strings.TrimSpace(manager.config.Updates.TUFRepositoryURL), "tuf_repository_url"); err != nil {
		return backendrelease.ResolvedRelease{}, nil, err
	}
	feed := backendrelease.SignedFeed{
		MetadataURL: manager.config.Updates.TUFRepositoryURL,
		TrustedRoot: root,
		Client:      manager.client,
		CacheDir:    filepath.Join(target.DataDir, "tuf", target.Name),
	}
	node := backendrelease.NodeFromHardware(info)
	content, trust, err := feed.FetchManifest(ctx, target.Name, node)
	if err != nil {
		return backendrelease.ResolvedRelease{}, nil, err
	}
	release, err := releaseFromSignedManifest(content, target, node, manager.config.Updates.IncludePrereleases)
	if err != nil {
		trust.Discard()
		return backendrelease.ResolvedRelease{}, nil, err
	}
	return release, trust, nil
}

func releaseFromSignedManifest(content []byte, target downloadTarget, node backendrelease.Node, includePrereleases bool) (backendrelease.ResolvedRelease, error) {
	manifest, err := backendrelease.ParseSignedManifest(content, target.Name, target.Source.RepositoryURL)
	if err != nil {
		return backendrelease.ResolvedRelease{}, err
	}
	return manifest.Resolve(backendrelease.ReleaseRequest{
		BackendID:          target.Name,
		AssetGlob:          target.Source.AssetGlob,
		Node:               node,
		IncludePrereleases: includePrereleases,
	})
}
