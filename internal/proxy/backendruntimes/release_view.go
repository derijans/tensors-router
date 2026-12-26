package backendruntimes

import (
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/backendrelease"
	"tensors-router/internal/siteapi"
)

func sourceView(source backendinventory.Source) siteapi.BackendSource {
	return siteapi.BackendSource{
		Kind: string(source.Kind), RepositoryURL: source.RepositoryURL, AssetPattern: source.AssetPattern,
		IncludePrereleases: source.IncludePrereleases, LinkURL: source.LinkURL, LinkSHA256: source.LinkSHA256,
		CheckIntervalHours: int(source.CheckInterval / time.Hour), ChangedAt: knownTime(source.ChangedAt),
	}
}

func updateView(status backendmanagement.UpdateStatus) siteapi.BackendUpdate {
	view := siteapi.BackendUpdate{
		State: string(status.State), CheckedAt: knownTime(status.Check.CheckedAt), SucceededAt: knownTime(status.Check.SucceededAt),
		RetryAt: knownTime(status.Check.RetryAt), Error: status.Check.Error,
	}
	if found := status.Check.Found; found != nil {
		view.Found = &siteapi.FoundBackendRelease{
			ReleaseID: found.ReleaseID, Version: found.Version, PublishedAt: knownTime(found.PublishedAt), Build: found.Build,
			Files: filesView(found.Files), Trust: string(found.Trust), Fallback: found.Fallback, NeedsChoice: found.NeedsChoice, Reason: found.Reason,
		}
	}
	return view
}

func releasesView(choices []backendrelease.ReleaseChoice) siteapi.BackendReleasesResponse {
	view := siteapi.BackendReleasesResponse{Releases: make([]siteapi.BackendReleaseChoice, len(choices))}
	for index, choice := range choices {
		view.Releases[index] = siteapi.BackendReleaseChoice{
			ReleaseID: choice.Release.ID, Version: choice.Release.Tag, PublishedAt: knownTime(choice.Release.PublishedAt),
			Prerelease: choice.Release.Prerelease, Builds: buildsView(choice.Builds),
		}
	}
	return view
}

func buildsView(builds []backendrelease.BuildChoice) []siteapi.BackendBuildChoice {
	view := make([]siteapi.BackendBuildChoice, len(builds))
	for index, build := range builds {
		view[index] = siteapi.BackendBuildChoice{
			FileName: build.Build.AssetName, Label: build.Build.Label(), Files: assetsView(build.Files),
			Recognized: build.Recognized, Recommended: build.Recommended, Signed: build.Signed, Problem: build.Problem,
		}
	}
	return view
}

func assetsView(assets []backendrelease.Asset) []siteapi.BackendFile {
	files := make([]siteapi.BackendFile, len(assets))
	for index, asset := range assets {
		files[index] = siteapi.BackendFile{Name: asset.Name, SHA256: asset.SHA256, SizeBytes: asset.Size}
	}
	return files
}
