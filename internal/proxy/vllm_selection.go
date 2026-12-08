package proxy

import (
	"net/http"
	"strings"

	"tensors-router/internal/catalog"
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
	if service.registry != nil {
		return selectClusterVLLMModel(service.registry.Models(), path)
	}
	if service.catalog == nil {
		return "", transportRouteError{http.StatusServiceUnavailable, "backend_unavailable", "vLLM model catalog is unavailable"}
	}
	models, err := service.catalog.List()
	if err != nil {
		return "", err
	}
	return service.selectCatalogVLLMModel(models, path)
}

func selectClusterVLLMModel(models []cluster.Model, path string) (string, error) {
	candidates := clusterSelectionCandidates(models, func(model cluster.Model) bool {
		return model.BackendMode == BackendModeVLLM && registryModelSupportsOpenAIPath(model, path)
	})
	return chooseSelectorlessModel(candidates, path, vllmSelectionFamily)
}

func (service *Service) selectCatalogVLLMModel(models []catalog.Model, path string) (string, error) {
	loadedFilenames := map[backendReadiness]string{}
	for _, readiness := range []backendReadiness{readinessText, readinessEmbeddings} {
		loadedFilenames[readiness] = service.settledRuntimeFilename(BackendModeVLLM, readiness)
	}
	candidates := make(map[string]selectionCandidate)
	for _, model := range models {
		mode, err := service.catalogModelBackendMode(model)
		if err != nil || mode != BackendModeVLLM || !modelSupportsOpenAIPath(model, service.backendMode, path) {
			continue
		}
		readiness := vllmReadinessForTask(path, model.VLLMTask)
		loadedFilename := loadedFilenames[readiness]
		candidates[model.Filename] = selectionCandidate{publicID: model.ID, loaded: loadedFilename != "" && model.Filename == loadedFilename}
	}
	return chooseSelectorlessModel(candidates, path, vllmSelectionFamily)
}
