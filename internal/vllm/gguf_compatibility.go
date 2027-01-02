package vllm

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"tensors-router/internal/gguf"
)

const IncompatibleGGUFWeightsMisread = "gguf_weights_misread"

type ModelIncompatibility struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func GGUFIncompatibilities(ggufPath string, snapshotPath string) ([]ModelIncompatibility, error) {
	modelFile, err := gguf.ReadModelFile(ggufPath)
	if err != nil {
		return nil, fmt.Errorf("read vllm.gguf.path: %w", err)
	}
	modelTypes, err := snapshotModelTypes(snapshotPath)
	if err != nil {
		return nil, fmt.Errorf("vllm.snapshot.path needs config.json and the tokenizer of the original model: %w", err)
	}
	if containsLlamaType(modelTypes) {
		return []ModelIncompatibility{misreadWeights()}, nil
	}
	return GGUFArchitectureIncompatibilities(modelFile.Metadata.Architecture), nil
}

func GGUFArchitectureIncompatibilities(architecture string) []ModelIncompatibility {
	if !misreadsGGUFWeightsOf(architecture) {
		return nil
	}
	return []ModelIncompatibility{misreadWeights()}
}

func misreadWeights() ModelIncompatibility {
	return ModelIncompatibility{
		Code:    IncompatibleGGUFWeightsMisread,
		Message: fmt.Sprintf("incompatible model: %s %s loads the weights of Llama-type models, which include Mistral, in the wrong order, so answers may be wrong", ggufPluginPackage, ggufPluginVersion),
	}
}

func containsLlamaType(modelTypes []string) bool {
	return slices.ContainsFunc(modelTypes, func(modelType string) bool {
		return modelType == "llama" || modelType == "mistral"
	})
}

func snapshotModelTypes(snapshotPath string) ([]string, error) {
	content, err := readBoundedRegularFile(SnapshotConfigPath(snapshotPath), maximumModelConfigBytes)
	if err != nil {
		return nil, err
	}
	var modelConfig struct {
		ModelType  string `json:"model_type"`
		TextConfig struct {
			ModelType string `json:"model_type"`
		} `json:"text_config"`
	}
	if err := json.Unmarshal(content, &modelConfig); err != nil {
		return nil, fmt.Errorf("decode config.json: %w", err)
	}
	return []string{strings.ToLower(modelConfig.ModelType), strings.ToLower(modelConfig.TextConfig.ModelType)}, nil
}

func incompatibilityText(reasons []ModelIncompatibility) string {
	messages := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		messages = append(messages, reason.Message)
	}
	return strings.Join(messages, "; ")
}
