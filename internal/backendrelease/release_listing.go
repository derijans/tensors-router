package backendrelease

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

type ReleaseChoices struct {
	Releases []ReleaseChoice
	Rolling  []ReleaseChoice
}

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
	Missing     *MissingRuntime
	fallback    bool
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
			choice := choiceOf(build, release.Assets, true)
			choice.Recommended, choice.fallback = recommended, recommended && recommendation.Fallback
			builds = append(builds, choice)
		}
	}
	if !filter.acceptsOther {
		return builds
	}
	for _, name := range catalog.Unrecognized {
		if canBeInstalled(name) && filter.matches(name) {
			builds = append(builds, choiceOf(Build{AssetName: name}, release.Assets, false))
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

func choiceOf(build Build, assets []Asset, recognized bool) BuildChoice {
	files := payloadsOf(build, assets)
	return BuildChoice{Build: build, Files: files, Recognized: recognized, Problem: installationProblem(files), Missing: build.missingRuntime()}
}

func installationProblem(files []Asset) string {
	for _, file := range files {
		if file.Size <= 0 {
			return fmt.Sprintf("GitHub names no size for %s, so its upload is probably not finished; check again later", file.Name)
		}
		if !ValidSHA256(file.SHA256) {
			return fmt.Sprintf("no SHA-256 is published for %s, so it cannot be checked; to install it anyway, change the source to a direct link to this file, or download and upload it", file.Name)
		}
	}
	return ""
}
