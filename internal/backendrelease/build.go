package backendrelease

import (
	"slices"

	"tensors-router/internal/backendkind"
)

type Build struct {
	AssetName        string
	OS               string
	Architecture     string
	Accelerator      string
	RuntimeVersion   string
	Variant          string
	Companions       []string
	CompanionMissing bool
	ManualOnly       bool
}

func (build Build) Label() string {
	return joinVariant(build.OS, build.Accelerator, build.RuntimeVersion, build.Variant, build.Architecture)
}

type BuildCatalog struct {
	Builds       []Build
	Unrecognized []string
}

type parsedAsset struct {
	build          Build
	isCompanion    bool
	needsCompanion bool
}

type assetParser func(assetName string) (parsedAsset, bool)

func assetParserFor(backendID string) (assetParser, bool) {
	switch backendID {
	case backendkind.KoboldCPP:
		return parseKoboldAsset, true
	case backendkind.LlamaServer:
		return parseLlamaAsset, true
	case backendkind.SDServer:
		return parseSDAsset, true
	case backendkind.WhisperServer:
		return parseWhisperAsset, true
	default:
		return nil, false
	}
}

func DescribeAssets(backendID string, assetNames []string) BuildCatalog {
	parse, known := assetParserFor(backendID)
	if !known {
		return BuildCatalog{Unrecognized: slices.Clone(assetNames)}
	}
	catalog := BuildCatalog{}
	var primaries, companions []parsedAsset
	for _, assetName := range assetNames {
		asset, understood := parse(assetName)
		switch {
		case !understood:
			catalog.Unrecognized = append(catalog.Unrecognized, assetName)
		case asset.isCompanion:
			companions = append(companions, asset)
		default:
			primaries = append(primaries, asset)
		}
	}
	for _, primary := range primaries {
		catalog.Builds = append(catalog.Builds, primary.withCompanions(companions))
	}
	catalog.Unrecognized = append(catalog.Unrecognized, unusedCompanions(companions, catalog.Builds)...)
	return catalog
}

func (primary parsedAsset) withCompanions(companions []parsedAsset) Build {
	build := primary.build
	if !primary.needsCompanion {
		return build
	}
	for _, companion := range companions {
		if companion.build.sharesRuntimeWith(build) {
			build.Companions = append(build.Companions, companion.build.AssetName)
		}
	}
	build.CompanionMissing = len(build.Companions) == 0
	return build
}

func (build Build) isSameVariantAs(other Build) bool {
	return build.sharesRuntimeWith(other) && build.Variant == other.Variant
}

func (build Build) sharesRuntimeWith(other Build) bool {
	return build.OS == other.OS && build.Architecture == other.Architecture && build.Accelerator == other.Accelerator && build.RuntimeVersion == other.RuntimeVersion
}

func unusedCompanions(companions []parsedAsset, builds []Build) []string {
	var unused []string
	for _, companion := range companions {
		name := companion.build.AssetName
		if !slices.ContainsFunc(builds, func(build Build) bool { return slices.Contains(build.Companions, name) }) {
			unused = append(unused, name)
		}
	}
	return unused
}
