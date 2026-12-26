package backendrelease

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

type runtimeVersion struct {
	major int
	minor int
	patch int
}

func parseRuntimeVersion(value string) (runtimeVersion, bool) {
	parts := strings.SplitN(strings.TrimSpace(value), ".", 4)
	numbers := [3]int{}
	for index, part := range parts {
		if index == len(numbers) {
			break
		}
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return runtimeVersion{}, false
		}
		numbers[index] = number
	}
	return runtimeVersion{major: numbers[0], minor: numbers[1], patch: numbers[2]}, true
}

func (version runtimeVersion) compare(other runtimeVersion) int {
	return cmp.Or(cmp.Compare(version.major, other.major), cmp.Compare(version.minor, other.minor), cmp.Compare(version.patch, other.patch))
}

func (version runtimeVersion) runsOnDriver(driver runtimeVersion) bool {
	return version.major < driver.major || version.major == driver.major && version.minor <= driver.minor
}

func buildsWithVersion(builds []Build, accept func(runtimeVersion) bool) []Build {
	return slices.DeleteFunc(slices.Clone(builds), func(build Build) bool {
		version, known := parseRuntimeVersion(build.RuntimeVersion)
		return !known || !accept(version)
	})
}

func newestVersionOf(builds []Build) []Build {
	return buildsAtExtreme(builds, func(candidate runtimeVersion, best runtimeVersion) bool { return candidate.compare(best) > 0 })
}

func oldestVersionOf(builds []Build) []Build {
	return buildsAtExtreme(builds, func(candidate runtimeVersion, best runtimeVersion) bool { return candidate.compare(best) < 0 })
}

func buildsAtExtreme(builds []Build, beats func(candidate runtimeVersion, best runtimeVersion) bool) []Build {
	var best runtimeVersion
	var selected []Build
	for _, build := range builds {
		version, known := parseRuntimeVersion(build.RuntimeVersion)
		if !known {
			continue
		}
		switch {
		case len(selected) == 0 || beats(version, best):
			best, selected = version, []Build{build}
		case version == best:
			selected = append(selected, build)
		}
	}
	return selected
}
