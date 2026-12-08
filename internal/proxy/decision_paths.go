package proxy

import (
	"slices"

	"tensors-router/internal/catalog"
)

const (
	pathSystemOne = "/v1/systemone"
	pathDecisions = "/v1/decisions"
)

var backendDecisionPaths = map[string][]string{
	BackendModeLlamaSDCPP: {pathSystemOne},
	BackendModeVLLM:       {pathSystemOne, pathDecisions},
}

func isDecisionPath(path string) bool {
	return path == pathSystemOne || path == pathDecisions
}

func selectorlessDecisionPath(path string) bool {
	return path == pathSystemOne
}

func modelServesDecisionPath(mode string, capabilities catalog.Capabilities, path string) bool {
	return capabilities.ServesDecisions() && slices.Contains(backendDecisionPaths[mode], path)
}
