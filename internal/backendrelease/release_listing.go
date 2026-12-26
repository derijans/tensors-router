package backendrelease

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

type ReleaseChoice struct {
	Release Release
	Builds  []BuildChoice
}

type BuildChoice struct {
	Build       Build
	Files       []Asset
	Recognized  bool
	Recommended bool
	Signed      bool
	Problem     string
}

type buildFilter struct {
	backendID    string
	node         Node
	assetPattern string
	acceptsOther bool
}

func officialBuilds(backendID string, node Node) buildFilter {
	return buildFilter{backendID: backendID, node: node}
}

func buildsOfRepository(backendID string, node Node, assetPattern string) buildFilter {
	return buildFilter{backendID: backendID, node: node, assetPattern: strings.TrimSpace(assetPattern), acceptsOther: true}
}

func ValidateAssetPattern(pattern string) error {
	if _, err := path.Match(pattern, "probe"); err != nil {
		return fmt.Errorf("the file name pattern %q is not valid: %w", pattern, err)
	}
	return nil
}

func ChoicesOfRepository(backendID string, node Node, assetPattern string, includePrereleases bool, releases []Release) []ReleaseChoice {
	return buildsOfRepository(backendID, node, assetPattern).choices(withFiles(releases, includePrereleases))
}

func withFiles(releases []Release, includePrereleases bool) []Release {
	return slices.DeleteFunc(newestFirst(releases), func(release Release) bool {
		return len(release.Assets) == 0 || release.Prerelease && !includePrereleases
	})
}

func (filter buildFilter) choices(releases []Release) []ReleaseChoice {
	choices := make([]ReleaseChoice, 0, len(releases))
	for _, release := range releases {
		if builds := filter.buildsIn(release); len(builds) > 0 {
			choices = append(choices, ReleaseChoice{Release: release, Builds: builds})
		}
	}
	return choices
}

func (filter buildFilter) buildsIn(release Release) []BuildChoice {
	catalog := DescribeAssets(filter.backendID, assetNames(release.Assets))
	recommendation := Recommend(filter.backendID, catalog, filter.node)
	var builds []BuildChoice
	for _, build := range catalog.Builds {
		if build.OS == filter.node.OS && build.Architecture == filter.node.Architecture && filter.matches(build.AssetName) {
			recommended := recommendation.Build != nil && recommendation.Build.AssetName == build.AssetName
			builds = append(builds, choiceOf(build, release.Assets, true, recommended))
		}
	}
	if !filter.acceptsOther {
		return builds
	}
	for _, name := range catalog.Unrecognized {
		if canBeInstalled(name) && filter.matches(name) {
			builds = append(builds, choiceOf(Build{AssetName: name}, release.Assets, false, false))
		}
	}
	return builds
}

func (filter buildFilter) matches(assetName string) bool {
	if filter.assetPattern == "" {
		return true
	}
	matched, err := path.Match(filter.assetPattern, assetName)
	return err == nil && matched
}

func canBeInstalled(assetName string) bool {
	lowerName := strings.ToLower(assetName)
	return isReleaseArchive(lowerName) || isBareProgram(lowerName)
}

func choiceOf(build Build, assets []Asset, recognized bool, recommended bool) BuildChoice {
	files := payloadsOf(build, assets)
	return BuildChoice{Build: build, Files: files, Recognized: recognized, Recommended: recommended, Problem: installationProblem(build, files)}
}

func installationProblem(build Build, files []Asset) string {
	if build.CompanionMissing {
		return "the CUDA runtime archive that this build needs is missing from the release"
	}
	for _, file := range files {
		if !ValidSHA256(file.SHA256) || file.Size <= 0 {
			return fmt.Sprintf("no SHA-256 is published for %s, so it cannot be checked", file.Name)
		}
	}
	return ""
}
