package backendrelease

import (
	"context"
	"errors"
	"slices"
	"time"
)

const shownDigestLength = 8

func (source OfficialSource) rollingBuilds(ctx context.Context) ([]Release, error) {
	if source.Kind.RollingRelease == "" {
		return nil, nil
	}
	published, err := source.GitHub.TaggedRelease(ctx, source.Kind.OfficialRepositoryURL, source.Kind.RollingRelease)
	if errors.Is(err, ErrReleaseGone) {
		return nil, nil
	}
	return oneReleasePerFile(published), err
}

func oneReleasePerFile(rolling Release) []Release {
	builds := make([]Release, len(rolling.Assets))
	for index, file := range rolling.Assets {
		builds[index] = Release{
			ID: rolling.Tag, Tag: FileVersion(rolling.Tag, file.UpdatedAt, file.SHA256), PublishedAt: file.UpdatedAt,
			Prerelease: rolling.Prerelease, Rolling: true, Assets: []Asset{file},
		}
	}
	return newestFirst(builds)
}

func FileVersion(name string, changedAt time.Time, digest string) string {
	date := ""
	if !changedAt.IsZero() {
		date = changedAt.UTC().Format(time.DateOnly)
	}
	return joinVariant(name, date, digest[:min(shownDigestLength, len(digest))])
}

func (source OfficialSource) updateOfRollingBuild(ctx context.Context, node Node, fileName string) (UpdateOffer, bool, error) {
	builds, err := source.rollingBuilds(ctx)
	index := slices.IndexFunc(builds, func(build Release) bool { return build.Assets[0].Name == fileName })
	if err != nil || index < 0 {
		return UpdateOffer{}, false, err
	}
	filter := officialBuilds(source.Kind.ID, node)
	choices := filter.buildsIn(builds[index])
	if len(choices) == 0 {
		return UpdateOffer{}, false, nil
	}
	offer := UpdateOffer{Release: builds[index], Reason: choices[0].Problem, SuitsNode: choices[0].Problem == ""}
	if offer.SuitsNode {
		offer.Build, offer.Files = choices[0].Build, choices[0].Files
	}
	return offer, true, nil
}

func (source OfficialSource) rollingOfferInsteadOf(ctx context.Context, regular UpdateOffer, node Node) (UpdateOffer, error) {
	builds, err := source.rollingBuilds(ctx)
	if err != nil {
		return UpdateOffer{}, err
	}
	if rolling := newestOffer(source.Kind.ID, node, builds); rolling.SuitsNode {
		return rolling, nil
	}
	return regular, nil
}

func (source OfficialSource) rollingChoices(ctx context.Context, node Node, regular []Release) ([]ReleaseChoice, error) {
	builds, err := source.rollingBuilds(ctx)
	if err != nil {
		return nil, err
	}
	var newest BuildCatalog
	if len(regular) > 0 {
		newest = DescribeAssets(source.Kind.ID, assetNames(regular[0].Assets))
	}
	choices := officialBuilds(source.Kind.ID, node).choices(builds)
	return slices.DeleteFunc(choices, func(choice ReleaseChoice) bool {
		return slices.ContainsFunc(newest.Builds, choice.Builds[0].Build.isSameVariantAs)
	}), nil
}

func (source OfficialSource) selectRollingBuild(ctx context.Context, node Node, confirmed ConfirmedBuild) (SelectedBuild, error) {
	if len(confirmed.SHA256) == 0 {
		return SelectedBuild{}, errConfirmationWithoutDigests
	}
	builds, err := source.rollingBuilds(ctx)
	if err != nil {
		return SelectedBuild{}, err
	}
	index := slices.IndexFunc(builds, func(build Release) bool { return build.Assets[0].Name == confirmed.FileName })
	if index < 0 {
		return SelectedBuild{}, ErrReleaseGone
	}
	selected, err := officialBuilds(source.Kind.ID, node).selectFrom(builds[index], confirmed)
	if err != nil {
		return SelectedBuild{}, err
	}
	return selected, confirmed.checkShownFiles(selected.Files)
}

func preferRollingBuild(regular []ReleaseChoice, rolling []ReleaseChoice) {
	suits := slices.ContainsFunc(rolling, func(choice ReleaseChoice) bool { return choice.Builds[0].Recommended && !choice.Builds[0].fallback })
	if !suits {
		return
	}
	for _, choice := range regular {
		for index := range choice.Builds {
			if choice.Builds[index].fallback {
				choice.Builds[index].Recommended = false
			}
		}
	}
}
