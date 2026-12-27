package backendrelease

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

var ErrUnsignedNotAccepted = errors.New("the signed feed does not name this build; confirm its release, file and SHA-256 to install it unsigned")

type ConfirmedBuild struct {
	ReleaseID      string
	FileName       string
	SHA256         []string
	AcceptUnsigned bool
}

type SelectedBuild struct {
	Release Release
	Build   Build
	Files   []Asset
	Signed  bool
}

type ConfirmationError struct {
	problem string
}

var errConfirmationWithoutDigests = &ConfirmationError{problem: "the confirmation needs the SHA-256 of every file that was shown"}

func (err *ConfirmationError) Error() string { return err.problem }

func (source OfficialSource) Select(ctx context.Context, node Node, confirmed ConfirmedBuild) (SelectedBuild, error) {
	signed, err := source.signedReleases(ctx, node)
	if err != nil {
		return SelectedBuild{}, err
	}
	filter := officialBuilds(source.Kind.ID, node)
	if release, exists := releaseByID(signed, confirmed.ReleaseID); exists {
		if selected, err := filter.selectFrom(release, confirmed); err == nil {
			selected.Signed = true
			return selected, confirmed.checkShownFiles(selected.Files)
		}
	}
	if !confirmed.AcceptUnsigned {
		return SelectedBuild{}, ErrUnsignedNotAccepted
	}
	if source.Kind.RollingRelease != "" && confirmed.ReleaseID == source.Kind.RollingRelease {
		return source.selectRollingBuild(ctx, node, confirmed)
	}
	selected, err := filter.selectPublished(ctx, source.GitHub, source.Kind.OfficialRepositoryURL, confirmed)
	if err != nil {
		return SelectedBuild{}, err
	}
	selected.Signed, err = signed.vouchFor(selected.Release.ID, selected.Files)
	return selected, err
}

func SelectFromRepository(ctx context.Context, published PublishedReleases, repositoryURL string, assetPattern string, backendID string, node Node, confirmed ConfirmedBuild) (SelectedBuild, error) {
	if !confirmed.AcceptUnsigned {
		return SelectedBuild{}, ErrUnsignedNotAccepted
	}
	return buildsOfRepository(backendID, node, assetPattern).selectPublished(ctx, published, repositoryURL, confirmed)
}

func (filter buildFilter) selectPublished(ctx context.Context, published PublishedReleases, repositoryURL string, confirmed ConfirmedBuild) (SelectedBuild, error) {
	if len(confirmed.SHA256) == 0 {
		return SelectedBuild{}, errConfirmationWithoutDigests
	}
	release, err := published.Release(ctx, repositoryURL, confirmed.ReleaseID)
	if err != nil {
		return SelectedBuild{}, err
	}
	selected, err := filter.selectFrom(release, confirmed)
	if err != nil {
		return SelectedBuild{}, err
	}
	return selected, confirmed.checkShownFiles(selected.Files)
}

func (filter buildFilter) selectFrom(release Release, confirmed ConfirmedBuild) (SelectedBuild, error) {
	builds := filter.buildsIn(release)
	index := slices.IndexFunc(builds, func(choice BuildChoice) bool { return choice.Build.AssetName == confirmed.FileName })
	if index < 0 {
		return SelectedBuild{}, &ConfirmationError{problem: fmt.Sprintf("release %s has no file %q for this node", release.Tag, confirmed.FileName)}
	}
	choice := builds[index]
	if choice.Problem != "" {
		return SelectedBuild{}, &ConfirmationError{problem: choice.Problem}
	}
	return SelectedBuild{Release: release, Build: choice.Build, Files: choice.Files}, nil
}

func (confirmed ConfirmedBuild) checkShownFiles(files []Asset) error {
	if len(confirmed.SHA256) == 0 {
		return nil
	}
	shown := slices.EqualFunc(files, confirmed.SHA256, func(file Asset, digest string) bool {
		return strings.EqualFold(file.SHA256, strings.TrimSpace(digest))
	})
	if !shown {
		return &ConfirmationError{problem: "the files of this release changed since they were shown; check again and confirm the new files"}
	}
	return nil
}
