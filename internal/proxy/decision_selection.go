package proxy

import (
	"context"
	"net/http"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

const decisionSelectionFamily = "decision"

func (service *Service) selectSelectorlessDecisionModel(ctx context.Context, path string) (string, error) {
	if service.registry != nil {
		return selectClusterDecisionModel(service.registry.Models(), path)
	}
	if service.catalog == nil {
		return "", transportRouteError{http.StatusServiceUnavailable, "backend_unavailable", "decision model catalog is unavailable"}
	}
	models, err := service.catalog.List()
	if err != nil {
		return "", err
	}
	return service.selectCatalogDecisionModel(ctx, models, path)
}

func selectClusterDecisionModel(models []cluster.Model, path string) (string, error) {
	candidates := clusterSelectionCandidates(models, func(model cluster.Model) bool {
		return registryModelSupportsOpenAIPath(model, path)
	})
	return chooseSelectorlessModel(candidates, path, decisionSelectionFamily)
}

type decisionRuntimeKey struct {
	mode      string
	readiness backendReadiness
}

func (service *Service) selectCatalogDecisionModel(ctx context.Context, models []catalog.Model, path string) (string, error) {
	loadedFilenames := map[decisionRuntimeKey]string{}
	candidates := make(map[string]selectionCandidate)
	for _, model := range models {
		mode, err := service.catalogModelBackendMode(model)
		if err != nil || !modelSupportsOpenAIPath(model, service.backendMode, path) || !service.catalogModelEnabled(ctx, model.ID) {
			continue
		}
		runtimeKey := decisionRuntimeKey{mode: mode, readiness: decisionRuntimeReadiness(model, mode, path)}
		loadedFilename, known := loadedFilenames[runtimeKey]
		if !known {
			loadedFilename = service.settledRuntimeFilename(runtimeKey.mode, runtimeKey.readiness)
			loadedFilenames[runtimeKey] = loadedFilename
		}
		candidates[model.Filename] = selectionCandidate{publicID: model.ID, loaded: loadedFilename != "" && model.Filename == loadedFilename}
	}
	return chooseSelectorlessModel(candidates, path, decisionSelectionFamily)
}

func decisionRuntimeReadiness(model catalog.Model, mode string, path string) backendReadiness {
	if mode != BackendModeVLLM || vllmReadinessForTask(path, model.VLLMTask) != readinessEmbeddings {
		return readinessText
	}
	return embeddingsReadiness(modelHasSeparateEmbeddings(model))
}

func (service *Service) catalogModelEnabled(ctx context.Context, modelID string) bool {
	enabled, err := service.localModelEnabled(ctx, modelID)
	return err == nil && enabled
}
