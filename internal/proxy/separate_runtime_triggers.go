package proxy

import (
	"context"
	"path/filepath"
	"strings"

	"tensors-router/internal/catalog"
	"tensors-router/internal/unloadpolicy"
)

func (service *Service) applySeparateRuntimeTriggers(ctx context.Context, loadingMode string, loadingFilename string, loadingModelID string) {
	if service.separatePool == nil {
		return
	}
	lanes := service.configLaneSet(loadingFilename)
	stems := configIdentitySet(loadingModelID, loadingFilename)
	victims := service.separatePool.removeUnpinnedWhere(func(entry *separateRuntimeEntry) bool {
		return entry.filename != loadingFilename && separateEntryTriggeredBy(entry.triggers, loadingMode, lanes, stems)
	})
	service.teardownSeparateEntries(ctx, victims)
}

func configIdentitySet(modelID string, filename string) map[string]struct{} {
	identities := map[string]struct{}{}
	if trimmed := strings.TrimSpace(modelID); trimmed != "" {
		identities[trimmed] = struct{}{}
	}
	base := filepath.Base(strings.TrimSpace(filename))
	if base != "" && base != "." {
		identities[base] = struct{}{}
		identities[strings.TrimSuffix(base, filepath.Ext(base))] = struct{}{}
	}
	return identities
}

func separateEntryTriggeredBy(triggers unloadpolicy.Selection, loadingMode string, lanes map[string]struct{}, identities map[string]struct{}) bool {
	for _, trigger := range triggers {
		if separateTriggerMatches(trigger, loadingMode, lanes, identities) {
			return true
		}
	}
	return false
}

func separateTriggerMatches(trigger string, loadingMode string, lanes map[string]struct{}, identities map[string]struct{}) bool {
	switch {
	case trigger == unloadpolicy.None:
		return false
	case trigger == unloadpolicy.All:
		return true
	case unloadpolicy.ValidLane(trigger):
		_, ok := lanes[unloadpolicy.Normalize(trigger)]
		return ok
	}
	if mode, ok := unloadpolicy.FamilyTarget(trigger); ok && mode == loadingMode {
		return true
	}
	id, ok := unloadpolicy.ConfigTarget(trigger)
	if !ok {
		return false
	}
	_, matched := identities[id]
	return matched
}

func (service *Service) configLaneSet(filename string) map[string]struct{} {
	lanes := map[string]struct{}{}
	if service.catalog == nil || strings.TrimSpace(filename) == "" {
		return lanes
	}
	models, err := service.catalog.List()
	if err != nil {
		return lanes
	}
	for _, model := range models {
		if model.Filename == filename {
			addModelUnloadLanes(lanes, model)
		}
	}
	return lanes
}

func addModelUnloadLanes(lanes map[string]struct{}, model catalog.Model) {
	separateEmbeddings := modelHasSeparateEmbeddings(model)
	laneFlags := []struct {
		lane    string
		present bool
	}{
		{unloadpolicy.Text, model.HasLLM || model.HasMultimodal || model.HasEmbeddings && !separateEmbeddings},
		{unloadpolicy.Embeddings, separateEmbeddings},
		{unloadpolicy.Image, model.HasImage},
		{unloadpolicy.Voice, model.HasVoice},
		{unloadpolicy.Music, model.HasMusic},
	}
	for _, flag := range laneFlags {
		if flag.present {
			lanes[flag.lane] = struct{}{}
		}
	}
}
