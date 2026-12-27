package backendmanagement

import (
	"context"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease"
)

func (manager *Manager) Releases(ctx context.Context, backendID string) (choices backendrelease.ReleaseChoices, err error) {
	kind, known := backendkind.Lookup(backendID)
	if !known {
		return backendrelease.ReleaseChoices{}, invalidRequest("unknown backend %q", backendID)
	}
	err = manager.withReleaseSources(ctx, func(ctx context.Context) error {
		source, err := manager.Source(ctx, backendID)
		if err != nil {
			return err
		}
		choices, err = manager.choicesOf(ctx, kind, source)
		return err
	})
	return choices, err
}

func (manager *Manager) choicesOf(ctx context.Context, kind backendkind.Kind, source backendinventory.Source) (backendrelease.ReleaseChoices, error) {
	node := manager.releases.node(ctx)
	switch source.Kind {
	case backendinventory.SourceOfficial:
		return manager.releases.official(kind).Choices(ctx, node)
	case backendinventory.SourceGitHub:
		published, err := manager.releases.published.Releases(ctx, source.RepositoryURL)
		if err != nil {
			return backendrelease.ReleaseChoices{}, err
		}
		return backendrelease.ReleaseChoices{Releases: backendrelease.ChoicesOfRepository(kind.ID, node, source.AssetPattern, source.IncludePrereleases, published)}, nil
	default:
		return backendrelease.ReleaseChoices{}, errSourceWithoutReleases()
	}
}

func errSourceWithoutReleases() error {
	return invalidRequest("a direct link has no releases to choose from")
}
