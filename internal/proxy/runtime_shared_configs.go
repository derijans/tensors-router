package proxy

import (
	"context"
	"slices"

	"tensors-router/internal/catalog"
)

func (service *Service) applySharedConfigs(status *NodeRuntimeStatus) {
	if service.catalog == nil {
		return
	}
	models, err := service.catalog.List()
	if err != nil {
		return
	}
	status.SharedTextConfigs = service.configsSharingRuntime(status.BackendMode, readinessText, models)
	status.SharedImageConfigs = service.configsSharingRuntime(status.BackendMode, readinessImage, models)
}

func (service *Service) configsSharingRuntime(mode string, readiness backendReadiness, models []catalog.Model) []string {
	runtime, err := service.runtimeForBackendMode(mode, readiness)
	if err != nil || runtime == nil {
		return nil
	}
	return slices.DeleteFunc(siblingConfigsServedBy(runtime.state, models), func(filename string) bool {
		return service.configRunsSeparate(context.Background(), mode, filename, readiness)
	})
}

func siblingConfigsServedBy(state *activeConfigState, models []catalog.Model) []string {
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.switching || state.filename == "" {
		return nil
	}
	var siblings []string
	for _, model := range models {
		if model.Filename != state.filename && activeConfigMatchesProfile(state, model.Filename, model.ChatTemplate) {
			siblings = append(siblings, model.Filename)
		}
	}
	return siblings
}

func (service *Service) runtimeServesConfigWithoutLoad(ctx context.Context, runtime *backendRuntime, mode string, configFilename string, readiness backendReadiness) bool {
	if !activeRuntimeSupportsConfig(runtime, configFilename, service.chatTemplateProfileForConfig(configFilename)) {
		return false
	}
	return currentRuntimeConfigFilename(runtime) == configFilename || !service.configRunsSeparate(ctx, mode, configFilename, readiness)
}
