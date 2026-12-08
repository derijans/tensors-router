package proxy

import (
	"tensors-router/internal/backendmode"
	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

type textPathProfile struct {
	mode          string
	vllmServing   bool
	vllmTask      string
	hasLLM        bool
	hasEmbeddings bool
	hasMultimodal bool
	capabilities  catalog.Capabilities
}

func catalogTextPathProfile(model catalog.Model, defaultMode string) textPathProfile {
	mode := backendmode.Normalize(model.BackendMode)
	return textPathProfile{
		mode:          effectiveMode(mode, defaultMode),
		vllmServing:   mode == BackendModeVLLM,
		vllmTask:      model.VLLMTask,
		hasLLM:        model.HasLLM,
		hasEmbeddings: model.HasEmbeddings,
		hasMultimodal: model.HasMultimodal,
		capabilities:  model.Capabilities,
	}
}

func clusterTextPathProfile(model cluster.Model) textPathProfile {
	mode := backendmode.Normalize(model.BackendMode)
	return textPathProfile{
		mode:          mode,
		vllmServing:   mode == BackendModeVLLM,
		vllmTask:      model.VLLMTask,
		hasLLM:        model.HasLLM,
		hasEmbeddings: model.HasEmbeddings,
		hasMultimodal: model.HasMultimodal,
		capabilities:  model.Capabilities,
	}
}

func (profile textPathProfile) supportsOpenAIPath(path string) bool {
	if isDecisionPath(path) {
		return modelServesDecisionPath(profile.mode, profile.capabilities, path) && profile.vllmTaskAllows(path)
	}
	if profile.vllmServing {
		return vllmTaskSupportsPath(profile.vllmTask, path)
	}
	generatesText := profile.capabilities.GeneratesText(profile.hasLLM)
	switch {
	case path == "/api/embed":
		return profile.hasEmbeddings
	case isEmbeddingsPath(path):
		return profile.hasEmbeddings || generatesText
	case isCorePath(path):
		return generatesText
	case isNonCoreGenerationPath(path):
		return profile.servesTextLane() && !profile.capabilities.ServesOnlyDecisions(profile.hasLLM)
	default:
		return profile.servesTextLane()
	}
}

func (profile textPathProfile) servesTextLane() bool {
	return profile.hasLLM || profile.hasEmbeddings || profile.hasMultimodal
}

func (profile textPathProfile) vllmTaskAllows(path string) bool {
	return !profile.vllmServing || vllmTaskSupportsPath(profile.vllmTask, path)
}

func isNonCoreGenerationPath(path string) bool {
	switch path {
	case "/v1/responses", "/v1/messages", pathOllamaGenerate, pathOllamaChat, "/api/v1/generate", "/api/extra/generate/stream":
		return true
	default:
		return false
	}
}

func effectiveMode(modelMode string, defaultMode string) string {
	if modelMode != "" {
		return modelMode
	}
	return backendmode.Normalize(defaultMode)
}
