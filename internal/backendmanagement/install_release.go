package backendmanagement

import (
	"context"
	"errors"
	"strings"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease"
)

type ReleaseInstallRequest struct {
	BackendID string
	Confirmed backendrelease.ConfirmedBuild
	Activate  bool
}

func (manager *Manager) InstallRelease(ctx context.Context, request ReleaseInstallRequest) (*Operation, error) {
	kind, known := backendkind.Lookup(request.BackendID)
	if !known {
		return nil, invalidRequest("unknown backend %q", request.BackendID)
	}
	if strings.TrimSpace(request.Confirmed.ReleaseID) == "" || strings.TrimSpace(request.Confirmed.FileName) == "" {
		return nil, invalidRequest("an install needs the release ID and the file name that were shown")
	}
	var install InstallRequest
	err := manager.withReleaseSources(ctx, func(ctx context.Context) error {
		source, err := manager.Source(ctx, kind.ID)
		if err != nil {
			return err
		}
		selected, err := manager.selectBuild(ctx, kind, source, request.Confirmed)
		if err != nil {
			return err
		}
		install = manager.installOf(kind.ID, source, selected)
		return nil
	})
	var confirmation *backendrelease.ConfirmationError
	if errors.As(err, &confirmation) {
		return nil, &InvalidRequestError{cause: err}
	}
	if err != nil {
		return nil, err
	}
	install.Activate = request.Activate
	return manager.Install(install)
}

func (manager *Manager) selectBuild(ctx context.Context, kind backendkind.Kind, source backendinventory.Source, confirmed backendrelease.ConfirmedBuild) (backendrelease.SelectedBuild, error) {
	node := manager.releases.node(ctx)
	switch source.Kind {
	case backendinventory.SourceOfficial:
		return manager.releases.official(kind).Select(ctx, node, confirmed)
	case backendinventory.SourceGitHub:
		return backendrelease.SelectFromRepository(ctx, manager.releases.published, source.RepositoryURL, source.AssetPattern, kind.ID, node, confirmed)
	default:
		return backendrelease.SelectedBuild{}, errSourceWithoutReleases()
	}
}

func (manager *Manager) installOf(backendID string, source backendinventory.Source, selected backendrelease.SelectedBuild) InstallRequest {
	payloads := make([]Payload, len(selected.Files))
	for index, file := range selected.Files {
		payloads[index] = manager.downloads.payload(file)
	}
	build := selected.Build.Label()
	if build == "" {
		build = nameWithoutEnding(selected.Build.AssetName)
	}
	return InstallRequest{
		BackendID: backendID,
		Provenance: backendinventory.Provenance{
			Version: selected.Release.Tag, Build: build,
			Origin: backendinventory.Origin(source.Kind), Trust: releaseTrust(selected.Signed), SourceURL: selected.Files[0].URL,
			ReleaseID: selected.Release.ID, ReleasePublishedAt: selected.Release.PublishedAt,
		},
		Payload:    payloads[0],
		Companions: payloads[1:],
	}
}
