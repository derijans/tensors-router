package catalog

import (
	"tensors-router/internal/backendmode"
	"tensors-router/internal/gguf"
)

const decisionTypeCacheSize = 64

type decisionTypeCache = stampedFileCache[string]

func newDecisionTypeCache(readModel func(path string) (gguf.ModelFile, error)) *decisionTypeCache {
	return newStampedFileCache(decisionTypeCacheSize, func(path string) (string, error) {
		model, err := readModel(path)
		return model.Metadata.DecisionType, err
	})
}

func (catalog *Catalog) applyDecisionCapability(model *Model, metadata configMetadata) {
	if model.BackendMode == backendmode.VLLM {
		catalog.applyVLLMDecisionCapability(model, metadata)
		return
	}
	if !model.HasLLM {
		return
	}
	decisionType, err := resolveDecisionType(metadata.DecisionType, llamaDecisionTypeVocabulary, func() string {
		return catalog.detectedDecisionType(metadata.ExplicitTextModelPath())
	})
	if err != nil {
		markDecisionTypeFailure(model, err)
		return
	}
	model.Capabilities.Decisions = decisionCapabilityForType(decisionType)
}

func (catalog *Catalog) DetectedDecisionCapability(textModelPath string) *DecisionCapability {
	return decisionCapabilityForType(catalog.detectedDecisionType(textModelPath))
}

func (catalog *Catalog) detectedDecisionType(textModelPath string) string {
	decisionType, err := catalog.decisionTypes.value(textModelPath)
	if err != nil {
		return ""
	}
	return decisionType
}
