package proxy

import "tensors-router/internal/cluster"

type settledRuntimeConfig struct {
	mode      string
	readiness backendReadiness
	filename  string
}

type settledRuntimeConfigs map[settledRuntimeConfig]struct{}

func (configs settledRuntimeConfigs) holds(mode string, readiness backendReadiness, filename string) bool {
	_, held := configs[settledRuntimeConfig{mode: mode, readiness: readiness, filename: filename}]
	return held
}

func (service *Service) settledRuntimeConfigs() settledRuntimeConfigs {
	configs := settledRuntimeConfigs{}
	for _, config := range service.settledFamilyRuntimeConfigs() {
		configs[config] = struct{}{}
	}
	for _, config := range service.settledSeparatePoolConfigs() {
		configs[config] = struct{}{}
	}
	return configs
}

func (service *Service) settledFamilyRuntimeConfigs() []settledRuntimeConfig {
	var configs []settledRuntimeConfig
	for _, family := range service.backendFamilies {
		if family == nil {
			continue
		}
		if filename := settledRuntimeFilename(family.textRuntime); filename != "" {
			configs = append(configs, settledRuntimeConfig{mode: family.mode, readiness: readinessText, filename: filename})
		}
		if filename := settledRuntimeFilename(family.embeddingsRuntime); filename != "" {
			configs = append(configs, settledRuntimeConfig{mode: family.mode, readiness: readinessEmbeddings, filename: filename})
		}
	}
	return configs
}

func (service *Service) settledSeparatePoolConfigs() []settledRuntimeConfig {
	var configs []settledRuntimeConfig
	for _, readiness := range []backendReadiness{readinessText, readinessEmbeddings} {
		for _, runtime := range service.separatePoolRuntimesServing(readiness) {
			if filename := settledRuntimeFilename(runtime); filename != "" {
				configs = append(configs, settledRuntimeConfig{mode: runtime.mode, readiness: readiness, filename: filename})
			}
		}
	}
	return configs
}

func settledRuntimeFilename(runtime *backendRuntime) string {
	if runtime == nil {
		return ""
	}
	runtime.state.mu.Lock()
	defer runtime.state.mu.Unlock()
	if runtime.state.switching {
		return ""
	}
	return runtime.state.filename
}

func registryModelSeparatesEmbeddings(model cluster.Model) bool {
	return model.Capabilities.Embeddings != nil && model.Capabilities.Embeddings.Separate
}

func selectionReadiness(model cluster.Model, path string) backendReadiness {
	readiness := readinessText
	if model.BackendMode == BackendModeVLLM {
		readiness = vllmReadinessForTask(path, model.VLLMTask)
	}
	if readiness == readinessEmbeddings {
		return embeddingsReadiness(registryModelSeparatesEmbeddings(model))
	}
	return readiness
}

func snapshotFlagLoaded(path string) func(cluster.Model) bool {
	return func(model cluster.Model) bool {
		if selectionReadiness(model, path) == readinessEmbeddings {
			return model.EmbeddingsLoaded
		}
		return model.Loaded
	}
}

func (service *Service) selectionLoaded(path string) func(cluster.Model) bool {
	settled := service.settledRuntimeConfigs()
	remoteLoaded := snapshotFlagLoaded(path)
	return func(model cluster.Model) bool {
		if model.NodeID != service.nodeID {
			return remoteLoaded(model)
		}
		return settled.holds(model.BackendMode, selectionReadiness(model, path), model.Filename)
	}
}
