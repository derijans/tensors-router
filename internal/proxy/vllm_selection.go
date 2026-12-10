package proxy

import (
	"net/http"
	"strings"

	"tensors-router/internal/cluster"
)

const vllmSelectionFamily = "vLLM"

func vllmRequestModelID(publicID string, modelID string, servedNames []string) string {
	for _, servedName := range servedNames {
		if strings.TrimSpace(servedName) == publicID {
			return publicID
		}
	}
	return modelID
}

func selectorlessVLLMPath(path string) bool {
	switch path {
	case pathClassify, pathScore, pathScoreV1, pathPooling, "/generative_scoring", "/invocations", "/tokenize", "/detokenize":
		return true
	default:
		return false
	}
}

func (service *Service) selectSelectorlessVLLMModel(path string) (string, error) {
	if service.registry == nil {
		return "", transportRouteError{http.StatusServiceUnavailable, "backend_unavailable", "vLLM model registry is unavailable"}
	}
	return selectClusterVLLMModel(service.registry.Models(), path, service.selectionLoaded(path))
}

func selectClusterVLLMModel(models []cluster.Model, path string, loaded func(cluster.Model) bool) (string, error) {
	candidates := clusterSelectionCandidates(models, func(model cluster.Model) bool {
		return model.BackendMode == BackendModeVLLM && registryModelSupportsOpenAIPath(model, path)
	}, loaded)
	return chooseSelectorlessModel(candidates, path, vllmSelectionFamily)
}
