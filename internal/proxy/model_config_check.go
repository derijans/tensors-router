package proxy

import "tensors-router/internal/loaderrors"

type modelConfigChecker interface {
	CheckModelConfig(filename string) error
}

type incompatibilityOverrider interface {
	OverriddenIncompatibility(filename string) string
}

type processPerConfigBackend interface {
	StartsProcessPerConfig() bool
}

func (service *Service) refuseUnloadableConfig(runtime *backendRuntime, modelID string, configFilename string, options modelConfigAcquireOptions) error {
	checker, ok := runtime.backend.(modelConfigChecker)
	if !ok || !options.forceReload && currentRuntimeConfigFilename(runtime) == configFilename {
		return nil
	}
	err := checker.CheckModelConfig(configFilename)
	if err == nil {
		service.logOverriddenIncompatibility(runtime.backend, modelID, configFilename)
		return nil
	}
	service.logger.Printf("model config refused model=%q config=%q error=%v", modelID, configFilename, err)
	service.recordLoadError(loaderrors.RecordInput{
		Phase:       loaderrors.PhaseConfigParse,
		Severity:    loaderrors.SeverityError,
		Source:      "proxy.refuseUnloadableConfig",
		ModelID:     modelID,
		ConfigName:  configFilename,
		Backend:     runtime.name,
		BackendMode: runtime.mode,
		Message:     err.Error(),
	})
	return err
}

func (service *Service) logOverriddenIncompatibility(backend Backend, modelID string, configFilename string) {
	overrider, ok := backend.(incompatibilityOverrider)
	if !ok {
		return
	}
	if reason := overrider.OverriddenIncompatibility(configFilename); reason != "" {
		service.logger.Printf("vllm.allow_incompatible_model is used model=%q config=%q reason=%q", modelID, configFilename, reason)
	}
}

func reloadStartsItsOwnProcess(backend Backend) bool {
	starter, ok := backend.(processPerConfigBackend)
	return ok && starter.StartsProcessPerConfig()
}
