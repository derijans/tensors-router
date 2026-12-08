package proxy

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"tensors-router/internal/cluster"
)

type selectionCandidate struct {
	publicID string
	loaded   bool
}

func clusterSelectionCandidates(models []cluster.Model, eligible func(cluster.Model) bool) map[string]selectionCandidate {
	candidates := make(map[string]selectionCandidate)
	for _, model := range models {
		if model.Disabled || !model.Available || !eligible(model) {
			continue
		}
		identity := firstNonEmpty(model.ConfigHash, model.Filename+"\x00"+model.LocalID)
		candidate := candidates[identity]
		if candidate.publicID == "" || model.PublicID == model.LocalID {
			candidate.publicID = model.PublicID
		}
		candidate.loaded = candidate.loaded || model.Loaded
		candidates[identity] = candidate
	}
	return candidates
}

func chooseSelectorlessModel(candidates map[string]selectionCandidate, path string, family string) (string, error) {
	loaded := make([]string, 0)
	available := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		available = append(available, candidate.publicID)
		if candidate.loaded {
			loaded = append(loaded, candidate.publicID)
		}
	}
	sort.Strings(loaded)
	sort.Strings(available)
	if len(loaded) == 1 {
		return loaded[0], nil
	}
	if len(loaded) > 1 || len(available) > 1 {
		return "", transportRouteError{http.StatusBadRequest, "ambiguous_model_selector", fmt.Sprintf("%s requires a model selector because multiple compatible %s models are available: %s", path, family, strings.Join(available, ", "))}
	}
	if len(available) == 1 {
		return available[0], nil
	}
	return "", transportRouteError{http.StatusServiceUnavailable, "backend_unavailable", fmt.Sprintf("%s has no compatible %s model", path, family)}
}

func (service *Service) settledRuntimeFilename(mode string, readiness backendReadiness) string {
	runtime, err := service.runtimeForBackendMode(mode, readiness)
	if err != nil || runtime == nil {
		return ""
	}
	runtime.state.mu.Lock()
	defer runtime.state.mu.Unlock()
	if runtime.state.switching {
		return ""
	}
	return runtime.state.filename
}

func (service *Service) automaticModelSelector(r *http.Request) (string, bool, error) {
	var selected string
	var err error
	switch {
	case selectorlessVLLMPath(r.URL.Path):
		selected, err = service.selectSelectorlessVLLMModel(r.URL.Path)
	case selectorlessDecisionPath(r.URL.Path):
		selected, err = service.selectSelectorlessDecisionModel(r.Context(), r.URL.Path)
	default:
		return "", false, nil
	}
	return selected, err == nil, err
}
