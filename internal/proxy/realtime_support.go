package proxy

import (
	"context"

	"tensors-router/internal/cluster"
)

func clusterModelSupportsRealtime(model cluster.Model) bool {
	return vllmRealtimeModel(model) || llamaRealtimeModel(model)
}

func vllmRealtimeModel(model cluster.Model) bool {
	return model.BackendMode == BackendModeVLLM && clusterModelSupportsSTT(model)
}

func llamaRealtimeModel(model cluster.Model) bool {
	return model.BackendMode == BackendModeLlamaSDCPP && model.Capabilities.ServesRealtime()
}

func realtimeReadiness(mode string) backendReadiness {
	if mode == BackendModeLlamaSDCPP {
		return readinessText
	}
	return readinessTranscription
}

func realtimeBackendModelID(requestedID string, model cluster.Model, route cluster.Route) string {
	if llamaRealtimeModel(model) {
		return route.LocalID
	}
	return vllmRequestModelID(requestedID, route.LocalID, model.ServedNames)
}

func (service *Service) resolveRealtimeModel(publicID string) (cluster.Model, bool) {
	if service.registry != nil {
		return service.registryRealtimeModel(publicID)
	}
	return service.catalogRealtimeModel(publicID)
}

func (service *Service) registryRealtimeModel(publicID string) (cluster.Model, bool) {
	for _, candidate := range service.registryRealtimeCandidates(publicID) {
		mode, err := service.clusterModelBackendMode(candidate)
		if err != nil {
			continue
		}
		candidate.BackendMode = mode
		if clusterModelSupportsRealtime(candidate) {
			return candidate, true
		}
	}
	return cluster.Model{}, false
}

func (service *Service) registryRealtimeCandidates(publicID string) []cluster.Model {
	candidates := make([]cluster.Model, 0, 2)
	if model, ok := service.registry.VoiceModel(publicID); ok {
		candidates = append(candidates, model)
	} else if model, ok := registryVLLMVoiceModelForServedName(service.registry.Models(), publicID); ok {
		candidates = append(candidates, model)
	}
	if model, ok := service.registry.RealtimeModel(publicID); ok {
		candidates = append(candidates, model)
	}
	return candidates
}

func (service *Service) catalogRealtimeModel(publicID string) (cluster.Model, bool) {
	model, ok, err := service.catalog.Resolve(publicID)
	if err != nil || !ok {
		return cluster.Model{}, false
	}
	mode, err := service.catalogModelBackendMode(model)
	if err != nil {
		return cluster.Model{}, false
	}
	candidate := cluster.Model{
		PublicID:     publicID,
		LocalID:      model.ID,
		Filename:     model.Filename,
		BackendMode:  mode,
		HasLLM:       model.HasLLM,
		HasVoice:     model.HasVoice,
		ServedNames:  append([]string{}, model.ServedNames...),
		VLLMTask:     model.VLLMTask,
		Capabilities: model.Capabilities,
	}
	return candidate, clusterModelSupportsRealtime(candidate)
}

func (service *Service) acquireRealtimeRoute(ctx context.Context, model cluster.Model) (cluster.Route, func(), bool) {
	if service.registry == nil {
		return cluster.Route{PublicID: model.PublicID, LocalID: model.LocalID, Filename: model.Filename, BackendMode: model.BackendMode}, func() {}, true
	}
	localHealthy := service.localBackendAvailableForRoute(ctx, model.BackendMode, realtimeReadiness(model.BackendMode))
	if llamaRealtimeModel(model) {
		return service.registry.AcquireRealtime(model.PublicID, localHealthy)
	}
	return service.registry.AcquireVoice(model.PublicID, localHealthy)
}
