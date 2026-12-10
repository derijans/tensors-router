package proxy

import (
	"net/http"

	"tensors-router/internal/cluster"
)

const decisionSelectionFamily = "decision"

func (service *Service) selectSelectorlessDecisionModel(path string) (string, error) {
	if service.registry == nil {
		return "", transportRouteError{http.StatusServiceUnavailable, "backend_unavailable", "decision model registry is unavailable"}
	}
	choice, err := selectClusterDecisionModel(service.registry.Models(), path, service.selectionLoaded(path))
	if err != nil {
		return "", err
	}
	service.decisionDefaultConflicts.report(service.logger, choice)
	return choice.publicID, nil
}

func selectClusterDecisionModel(models []cluster.Model, path string, loaded func(cluster.Model) bool) (decisionModelChoice, error) {
	candidates := clusterSelectionCandidates(models, func(model cluster.Model) bool {
		return registryModelSupportsOpenAIPath(model, path)
	}, loaded)
	return chooseSelectorlessDecisionModel(candidates, path)
}
