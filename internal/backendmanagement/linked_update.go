package backendmanagement

import (
	"context"
	"slices"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendrelease"
)

func (manager *Manager) lookAtLink(ctx context.Context, source backendinventory.Source) (*backendinventory.FoundRelease, error) {
	name, err := linkedFileName(source.LinkURL)
	if err != nil {
		return nil, err
	}
	file, published := manager.publishedFile(ctx, source.LinkURL)
	if !published {
		if file, err = manager.downloads.describe(ctx, backendrelease.Asset{Name: name, URL: source.LinkURL}); err != nil {
			return nil, err
		}
	}
	return &backendinventory.FoundRelease{
		Version: linkedVersion(file), PublishedAt: file.ModifiedAt, Build: nameWithoutEnding(name),
		Files: []backendinventory.Payload{file}, Trust: source.LinkTrust(),
	}, nil
}

func (manager *Manager) publishedFile(ctx context.Context, link string) (backendinventory.Payload, bool) {
	linked, isReleaseFile := backendrelease.ParseGitHubReleaseFile(link)
	if !isReleaseFile {
		return backendinventory.Payload{}, false
	}
	release, err := manager.releases.published.TaggedRelease(ctx, linked.Repository.URL(), linked.Tag)
	index := slices.IndexFunc(release.Assets, func(asset backendrelease.Asset) bool { return asset.Name == linked.FileName })
	if err != nil || index < 0 || release.Assets[index].SHA256 == "" {
		return backendinventory.Payload{}, false
	}
	asset := release.Assets[index]
	return backendinventory.Payload{Name: asset.Name, SHA256: asset.SHA256, SizeBytes: asset.Size, ModifiedAt: asset.UpdatedAt}, true
}

func linkedVersion(file backendinventory.Payload) string {
	return backendrelease.FileVersion("", file.ModifiedAt, file.SHA256)
}

func linkState(check backendinventory.UpdateCheck, source backendinventory.Source, active backendinventory.Installation, history []backendinventory.Installation) UpdateState {
	switch {
	case check.CheckedAt.IsZero():
		return UpdateNotChecked
	case check.Error != "":
		return UpdateCheckFailed
	case check.Found == nil || len(check.Found.Files) != 1:
		return UpdateNoBuild
	}
	remote := check.Found.Files[0]
	comparedWith := func(installation backendinventory.Installation) backendinventory.Comparison {
		if len(installation.Payloads) != 1 {
			return backendinventory.OtherContent
		}
		return installation.Payloads[0].CompareWith(remote)
	}
	isCurrent := func(installation backendinventory.Installation) bool {
		return comparedWith(installation) == backendinventory.SameContent
	}
	if active.ID != "" && isCurrent(active) {
		return UpdateUpToDate
	}
	usable := slices.DeleteFunc(slices.Clone(history), func(installation backendinventory.Installation) bool { return !installation.HasFiles() })
	if slices.ContainsFunc(usable, isCurrent) {
		return UpdateNotInUse
	}
	fromLink := slices.DeleteFunc(usable, func(installation backendinventory.Installation) bool { return installation.SourceURL != source.LinkURL })
	switch {
	case len(fromLink) == 0:
		return UpdateNotInstalled
	case comparedWith(fromLink[0]) == backendinventory.UnknownContent:
		return UpdateUnknownVersion
	default:
		return UpdateAvailable
	}
}

func installationsOf(backendID string, history []backendinventory.Installation) []backendinventory.Installation {
	return slices.DeleteFunc(slices.Clone(history), func(installation backendinventory.Installation) bool { return installation.BackendID != backendID })
}
