package backendrelease

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"tensors-router/internal/backendkind"
)

type PublishedReleases interface {
	Releases(ctx context.Context, repositoryURL string) ([]Release, error)
	Release(ctx context.Context, repositoryURL string, releaseID string) (Release, error)
	TaggedRelease(ctx context.Context, repositoryURL string, tag string) (Release, error)
}

type ManifestReader interface {
	ReadManifest(ctx context.Context, backendID string, node Node) ([]byte, error)
}

type OfficialSource struct {
	Kind   backendkind.Kind
	Feed   ManifestReader
	GitHub PublishedReleases
}

func (source OfficialSource) Newest(ctx context.Context, node Node, rollingFileInUse string) (UpdateOffer, error) {
	signed, err := source.signedReleases(ctx, node)
	if err != nil {
		return UpdateOffer{}, err
	}
	if rollingFileInUse != "" {
		if offer, offered, err := source.updateOfRollingBuild(ctx, node, rollingFileInUse); offered || err != nil {
			return offer, err
		}
	}
	offer, err := source.newestRegularRelease(ctx, node, signed)
	if err != nil || offer.SuitsNode {
		return offer, err
	}
	return source.rollingOfferInsteadOf(ctx, offer, node)
}

func (source OfficialSource) newestRegularRelease(ctx context.Context, node Node, signed signedReleases) (UpdateOffer, error) {
	if offer := newestOffer(source.Kind.ID, node, signed); offer.SuitsNode {
		offer.Signed = true
		return offer, nil
	}
	published, err := source.GitHub.Releases(ctx, source.Kind.OfficialRepositoryURL)
	if err != nil {
		return UpdateOffer{}, err
	}
	offer := newestOffer(source.Kind.ID, node, withFiles(published, source.Kind.FollowsPrereleases))
	offer.Signed, err = signed.vouchFor(offer.Release.ID, offer.Files)
	return offer, err
}

func (source OfficialSource) Choices(ctx context.Context, node Node) (ReleaseChoices, error) {
	signed, err := source.signedReleases(ctx, node)
	if err != nil {
		return ReleaseChoices{}, err
	}
	published, err := source.GitHub.Releases(ctx, source.Kind.OfficialRepositoryURL)
	if err != nil {
		return ReleaseChoices{}, err
	}
	releases := withFiles(published, source.Kind.FollowsPrereleases)
	for _, release := range signed {
		if _, listed := releaseByID(releases, release.ID); !listed {
			releases = append(releases, release)
		}
	}
	releases = newestFirst(releases)
	choices := officialBuilds(source.Kind.ID, node).choices(releases)
	for _, choice := range choices {
		for index := range choice.Builds {
			build := &choice.Builds[index]
			if build.Signed, err = signed.vouchFor(choice.Release.ID, build.Files); err != nil {
				build.Problem = err.Error()
			}
		}
	}
	rolling, err := source.rollingChoices(ctx, node, releases)
	if err != nil {
		return ReleaseChoices{}, err
	}
	preferRollingBuild(choices, rolling)
	return ReleaseChoices{Releases: choices, Rolling: rolling}, nil
}

type signedReleases []Release

func (source OfficialSource) signedReleases(ctx context.Context, node Node) (signedReleases, error) {
	content, err := source.Feed.ReadManifest(ctx, source.Kind.ID, node)
	if errors.Is(err, ErrPlatformNotInFeed) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the signed feed cannot be trusted now, so nothing is offered: %w", err)
	}
	manifest, err := ParseSignedManifest(content, source.Kind.ID, source.Kind.OfficialRepositoryURL)
	if err != nil {
		return nil, err
	}
	releases, err := manifest.releases(source.Kind.FollowsPrereleases || manifest.PrereleaseChannel)
	if err != nil {
		return nil, fmt.Errorf("trusted %s manifest: %w", source.Kind.ID, err)
	}
	return withFiles(releases, true), nil
}

func (signed signedReleases) vouchFor(releaseID string, files []Asset) (bool, error) {
	release, exists := releaseByID(signed, releaseID)
	if !exists || len(files) == 0 {
		return false, nil
	}
	vouched := true
	for _, file := range files {
		index := slices.IndexFunc(release.Assets, func(asset Asset) bool { return asset.Name == file.Name })
		if index < 0 {
			vouched = false
			continue
		}
		if !strings.EqualFold(release.Assets[index].SHA256, file.SHA256) || release.Assets[index].Size != file.Size {
			return false, fmt.Errorf("%s of release %s differs from the file that the signed feed names, so it is not used; this can happen for some hours after the project replaced the file: check again later, or download the file, check it yourself and upload it", file.Name, release.Tag)
		}
	}
	return vouched, nil
}

func releaseByID(releases []Release, releaseID string) (Release, bool) {
	index := slices.IndexFunc(releases, func(release Release) bool { return release.ID == releaseID })
	if index < 0 {
		return Release{}, false
	}
	return releases[index], true
}
