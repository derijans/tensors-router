package backendrelease

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"tensors-router/internal/backendkind"
)

var errNoUsableBuild = errors.New("no usable build")

func selectReleasePayloads(request ReleaseRequest, assets []Asset) ([]Asset, error) {
	if strings.TrimSpace(request.AssetGlob) != "" {
		return selectGlobbedPayload(request.BackendID, assets, request.AssetGlob)
	}
	recommendation := Recommend(request.BackendID, DescribeAssets(request.BackendID, assetNames(assets)), request.Node)
	if recommendation.NeedsChoice {
		return nil, errors.New(recommendation.Reason)
	}
	if recommendation.Build == nil || recommendation.leavesGPUUnused() {
		return nil, fmt.Errorf("%w: %s", errNoUsableBuild, recommendation.Reason)
	}
	return payloadsOf(*recommendation.Build, assets), nil
}

func selectGlobbedPayload(backendID string, assets []Asset, assetGlob string) ([]Asset, error) {
	matches := make([]Asset, 0, 1)
	for _, asset := range assets {
		matched, err := path.Match(assetGlob, asset.Name)
		if err != nil {
			return nil, fmt.Errorf("invalid asset glob %q: %w", assetGlob, err)
		}
		if matched && isPrimaryAsset(backendID, asset.Name) {
			matches = append(matches, asset)
		}
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("%w: asset glob %q matched no primary %s asset", errNoUsableBuild, assetGlob, backendID)
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("asset glob %q must match exactly one primary %s asset, matched %d", assetGlob, backendID, len(matches))
	}
	return matches, nil
}

func payloadsOf(build Build, assets []Asset) []Asset {
	payloads := make([]Asset, 0, 1+len(build.Companions))
	for _, name := range append([]string{build.AssetName}, build.Companions...) {
		index := slices.IndexFunc(assets, func(asset Asset) bool { return asset.Name == name })
		payloads = append(payloads, assets[index])
	}
	return payloads
}

func assetNames(assets []Asset) []string {
	names := make([]string, len(assets))
	for index, asset := range assets {
		names[index] = asset.Name
	}
	return names
}

func isPrimaryAsset(backendID string, name string) bool {
	lowerName := strings.ToLower(name)
	if strings.Contains(lowerName, "cudart") || strings.Contains(lowerName, "checksum") || strings.HasSuffix(lowerName, ".sha256") || strings.HasSuffix(lowerName, ".sig") {
		return false
	}
	switch backendID {
	case backendkind.LlamaServer:
		return strings.Contains(lowerName, "llama") && isReleaseArchive(lowerName)
	case backendkind.SDServer:
		return (strings.Contains(lowerName, "stable") || strings.HasPrefix(lowerName, "sd-")) && isReleaseArchive(lowerName)
	case backendkind.WhisperServer:
		return strings.HasPrefix(lowerName, "whisper-") && strings.Contains(lowerName, "bin") && isReleaseArchive(lowerName)
	default:
		return strings.Contains(lowerName, "kobold") && (isReleaseArchive(lowerName) || isBareProgram(lowerName))
	}
}

func isReleaseArchive(lowerName string) bool {
	return slices.ContainsFunc(releaseArchiveEndings, func(ending string) bool { return strings.HasSuffix(lowerName, ending) })
}

func isBareProgram(lowerName string) bool {
	return strings.HasSuffix(lowerName, ".exe") || !strings.Contains(lowerName, ".")
}
