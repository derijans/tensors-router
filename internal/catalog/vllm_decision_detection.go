package catalog

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"tensors-router/internal/vllm"
)

const vllmArchitectureCacheSize = 64

var errVLLMGenerationDecisionRunsSeparate = errors.New("router_run_separate is not supported for vLLM decision models on the generation runner; only pooling-runner decision models run separately")

type vllmArchitectureCache = stampedFileCache[string]

func newVLLMArchitectureCache(readConfigArchitecture vllm.ConfigArchitectureReader) *vllmArchitectureCache {
	return newStampedFileCache(vllmArchitectureCacheSize, readConfigArchitecture)
}

func vllmDecisionTypeVocabulary() decisionTypeVocabulary {
	return decisionTypeVocabulary{backend: "vLLM", types: vllm.DecisionStrategies()}
}

func (catalog *Catalog) applyVLLMDecisionCapability(model *Model, metadata configMetadata) {
	vocabulary := vllmDecisionTypeVocabulary()
	decisionType, err := resolveDecisionType(metadata.DecisionType, vocabulary, func() string {
		return catalog.detectedVLLMDecisionType(vllmSnapshotPath(model.Path, metadata.VLLM.Snapshot.Path))
	})
	if err != nil {
		markDecisionTypeFailure(model, fmt.Errorf("%w; vLLM decision types: %s", err, strings.Join(vocabulary.types, ", ")))
		return
	}
	model.Capabilities.Decisions = vllmDecisionCapability(decisionType, model.VLLMTask, metadata.VLLM.ServeArgs)
	if metadata.RunsSeparate() && model.Capabilities.Decisions != nil && vllm.ClassifyTask(model.VLLMTask) == vllm.TaskFamilyGeneration {
		markDecisionTypeFailure(model, errVLLMGenerationDecisionRunsSeparate)
	}
}

func vllmSnapshotPath(configPath string, snapshot string) string {
	if strings.TrimSpace(snapshot) == "" {
		return ""
	}
	return vllm.ResolveModelPath(filepath.Dir(configPath), snapshot)
}

func (catalog *Catalog) detectedVLLMDecisionType(snapshotPath string) string {
	architecture, err := vllm.SnapshotArchitecture(snapshotPath, catalog.vllmArchitectures.value)
	if err != nil {
		return ""
	}
	readout, found := vllm.DecisionReadoutForArchitecture(architecture)
	if !found {
		return ""
	}
	return readout.Strategy
}

func vllmDecisionCapability(decisionType string, task string, serveArguments []string) *DecisionCapability {
	readout, found := vllm.DecisionReadoutForStrategy(decisionType)
	if !found || !readout.ServableBy(task, serveArguments) {
		return nil
	}
	return &DecisionCapability{Type: readout.Strategy, GeneratesText: readout.Family == vllm.TaskFamilyGeneration}
}
