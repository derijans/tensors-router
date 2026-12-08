package vllm

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	DecisionThreeArchitecture = "D3ForSequenceClassification"
	maximumModelConfigBytes   = 1 << 20
	modelConfigFilename       = "config.json"
	decisionConfigFilename    = "decision_config.json"
)

var errEmptySnapshotPath = errors.New("vLLM snapshot path is empty")

type ConfigArchitectureReader func(configPath string) (string, error)

func SnapshotConfigPath(snapshotPath string) string {
	return filepath.Join(snapshotPath, modelConfigFilename)
}

func SnapshotArchitecture(snapshotPath string, readConfigArchitecture ConfigArchitectureReader) (string, error) {
	if strings.TrimSpace(snapshotPath) == "" {
		return "", errEmptySnapshotPath
	}
	if snapshotHasDecisionConfig(snapshotPath) {
		return DecisionThreeArchitecture, nil
	}
	return readConfigArchitecture(SnapshotConfigPath(snapshotPath))
}

func snapshotHasDecisionConfig(snapshotPath string) bool {
	info, err := os.Lstat(filepath.Join(snapshotPath, decisionConfigFilename))
	return err == nil && info.Mode().IsRegular()
}

func ReadConfigArchitecture(configPath string) (string, error) {
	content, err := readBoundedRegularFile(configPath, maximumModelConfigBytes)
	if err != nil {
		return "", err
	}
	var modelConfig struct {
		Architectures []string `json:"architectures"`
	}
	if err := json.Unmarshal(content, &modelConfig); err != nil {
		return "", fmt.Errorf("decode %q: %w", configPath, err)
	}
	if len(modelConfig.Architectures) == 0 || strings.TrimSpace(modelConfig.Architectures[0]) == "" {
		return "", fmt.Errorf("%q names no architecture", configPath)
	}
	return strings.TrimSpace(modelConfig.Architectures[0]), nil
}

func ResolveModelPath(configDirectory string, value string) string {
	value = strings.TrimSpace(value)
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Join(configDirectory, value)
}
