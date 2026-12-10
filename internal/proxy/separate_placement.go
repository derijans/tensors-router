package proxy

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"tensors-router/internal/catalog"
	"tensors-router/internal/unloadpolicy"
)

var errSeparateRuntimeUnsupportedLane = errors.New("separate_runtime_unsupported_lane")

type separatePlacement struct {
	runSeparate bool
	poolLane    SeparatePoolLane
	triggers    unloadpolicy.Selection
}

func (service *Service) separatePlacementFor(ctx context.Context, mode string, readiness backendReadiness, metadata catalog.RuntimeConfig, model catalog.Model) (separatePlacement, error) {
	override, overridden, err := service.storedSeparateRuntimeOverride(ctx, model.ID)
	if err != nil {
		return separatePlacement{}, err
	}
	if overridden {
		if override.runSeparate {
			if err := rejectUnpooledReadiness(mode, readiness); err != nil {
				return separatePlacement{}, err
			}
		}
		override.poolLane = separatePoolLaneForReadiness(readiness)
		return override, nil
	}
	triggers, err := unloadpolicy.ResolveSelection(metadata.RouterUnloadPolicy)
	if err != nil {
		return separatePlacement{}, err
	}
	placement := separatePlacement{poolLane: separatePoolLaneForReadiness(readiness), triggers: triggers}
	placement.runSeparate = metadata.RunsSeparate() && (readiness == readinessEmbeddings || residentDecisionReadiness(mode, readiness, model))
	return placement, nil
}

func residentDecisionReadiness(mode string, readiness backendReadiness, model catalog.Model) bool {
	return readiness == readinessText && model.Capabilities.ServesDecisions() && len(backendDecisionPaths[mode]) > 0
}

func (service *Service) storedSeparateRuntimeOverride(ctx context.Context, modelID string) (separatePlacement, bool, error) {
	if service.modelStateStore == nil || strings.TrimSpace(modelID) == "" {
		return separatePlacement{}, false, nil
	}
	settings, present, err := service.modelStateStore.SeparateRuntime(ctx, modelID)
	if err != nil || !present {
		return separatePlacement{}, false, err
	}
	triggers, err := unloadpolicy.ResolveSelection(unloadpolicy.Selection(settings.UnloadTriggers))
	if err != nil {
		return separatePlacement{}, false, err
	}
	return separatePlacement{runSeparate: settings.RunSeparate, triggers: triggers}, true, nil
}

func rejectUnpooledReadiness(mode string, readiness backendReadiness) error {
	if mode != BackendModeLlamaSDCPP {
		return nil
	}
	switch readiness {
	case readinessImage, readinessSpeech, readinessTranscription, readinessMusic:
		return fmt.Errorf("%w: %s cannot run %s configs in the separate runtime pool", errSeparateRuntimeUnsupportedLane, mode, separateLaneLabel(readiness))
	}
	return nil
}

func (service *Service) rejectUnpooledSeparateOverride(model catalog.Model, runSeparate bool) error {
	if !runSeparate {
		return nil
	}
	mode, err := service.catalogModelBackendMode(model)
	if err != nil {
		return err
	}
	if mode == BackendModeLlamaSDCPP && (model.HasImage || model.HasVoice || model.HasMusic) {
		return fmt.Errorf("%w: %s cannot run image, voice or music configs in the separate runtime pool", errSeparateRuntimeUnsupportedLane, mode)
	}
	return nil
}
