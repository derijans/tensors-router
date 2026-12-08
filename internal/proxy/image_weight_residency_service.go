package proxy

import (
	"encoding/json"
	"time"

	"tensors-router/internal/catalog"
)

const imageWeightResidencyTTLKey = "sdweightresidencyttl"

func (service *Service) imageWeightResidencyTTL(filename string) (time.Duration, bool) {
	model, ok := service.catalogModelForFilename(filename)
	if !ok {
		return 0, false
	}
	mode, err := service.catalogModelBackendMode(model)
	if err != nil || mode != BackendModeLlamaSDCPP {
		return 0, false
	}
	var seconds int
	if json.Unmarshal(model.Options[imageWeightResidencyTTLKey], &seconds) != nil || seconds < 0 {
		return 0, false
	}
	return time.Duration(seconds) * time.Second, true
}

func (service *Service) idleImageRuntime(state *activeConfigState) (idleRuntimeSnapshot, bool) {
	return idleImageRuntimeOf(state)
}

func (service *Service) releaseIdleImageWeights(state *activeConfigState, idle idleRuntimeSnapshot) {
	releaseIdleImageWeights(state, idle)
}

func (service *Service) catalogModelForFilename(filename string) (catalog.Model, bool) {
	if service.catalog == nil || filename == "" {
		return catalog.Model{}, false
	}
	models, err := service.catalog.List()
	if err != nil {
		return catalog.Model{}, false
	}
	for _, model := range models {
		if model.Filename == filename {
			return model, true
		}
	}
	return catalog.Model{}, false
}
