package backendmanagement

import (
	"context"
	"slices"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendrelease"
)

type storedReleases struct {
	github    *backendrelease.GitHubReleases
	inventory *backendinventory.Store
	now       func() time.Time
}

type releaseLookup func(ctx context.Context, knownETag string) (backendrelease.ReleaseListing, error)

func (stored *storedReleases) Releases(ctx context.Context, repositoryURL string) ([]backendrelease.Release, error) {
	return stored.lookUp(ctx, repositoryURL, func(ctx context.Context, knownETag string) (backendrelease.ReleaseListing, error) {
		return stored.github.List(ctx, repositoryURL, knownETag)
	})
}

func (stored *storedReleases) TaggedRelease(ctx context.Context, repositoryURL string, tag string) (backendrelease.Release, error) {
	releases, err := stored.lookUp(ctx, taggedReleaseAddress(repositoryURL, tag), func(ctx context.Context, knownETag string) (backendrelease.ReleaseListing, error) {
		return stored.github.Tagged(ctx, repositoryURL, tag, knownETag)
	})
	if err != nil {
		return backendrelease.Release{}, err
	}
	if len(releases) == 0 {
		return backendrelease.Release{}, backendrelease.ErrReleaseGone
	}
	return releases[0], nil
}

func taggedReleaseAddress(repositoryURL string, tag string) string {
	return repositoryURL + "/releases/tag/" + tag
}

func (stored *storedReleases) lookUp(ctx context.Context, address string, ask releaseLookup) ([]backendrelease.Release, error) {
	known, err := stored.inventory.Read().ReleaseList(ctx, address)
	if err != nil {
		return nil, err
	}
	if age := stored.now().Sub(known.FetchedAt); age >= 0 && age < freshReleaseListAge {
		return known.Releases, nil
	}
	listing, err := ask(ctx, known.ETag)
	if err != nil {
		return nil, err
	}
	if !listing.NotModified {
		known.ETag, known.Releases = listing.ETag, listing.Releases
	}
	known.FetchedAt = stored.now()
	return known.Releases, stored.inventory.Change(ctx, func(records backendinventory.Records) error {
		return records.PutReleaseList(ctx, known)
	})
}

func (stored *storedReleases) Release(ctx context.Context, repositoryURL string, releaseID string) (backendrelease.Release, error) {
	known, err := stored.inventory.Read().ReleaseList(ctx, repositoryURL)
	if err != nil {
		return backendrelease.Release{}, err
	}
	index := slices.IndexFunc(known.Releases, func(release backendrelease.Release) bool { return release.ID == releaseID })
	if index >= 0 {
		return known.Releases[index], nil
	}
	return stored.github.Release(ctx, repositoryURL, releaseID)
}
