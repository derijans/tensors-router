package vllm

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	ggufExtension      = ".gguf"
	runGGUFElsewhere   = "set backend_mode to llama_sdcpp or kobold to run the GGUF file"
	nameGGUFInSection  = "name it in vllm.gguf (NVIDIA only, experimental)"
	useOriginalWeights = "use a Hugging Face snapshot of the original model"
)

var ErrMCPUnsupported = errors.New("vLLM does not support MCP servers; turn mcp_enabled off, or set backend_mode to llama_sdcpp or kobold")

var snapshotWeightExtensions = []string{".safetensors", ".bin", ".pt", ".pth"}

func CheckModelConfig(path string, policy ModelPolicy) error {
	if err := modelConfigProblem(path, policy); err != nil {
		return modelConfigError(path, err)
	}
	return nil
}

func modelConfigError(path string, err error) error {
	return fmt.Errorf("model config %q cannot run on vLLM: %w", filepath.Base(path), err)
}

func modelConfigProblem(path string, policy ModelPolicy) error {
	configuration, err := LoadModelConfig(path)
	if err != nil {
		return err
	}
	if err := policy.Check(configuration); err != nil {
		return err
	}
	if configuration.GGUF != nil {
		return checkGGUFModel(configuration)
	}
	return checkSnapshotWeights(configuration.Snapshot.Path)
}

func missingSectionError(content []byte) error {
	ggufPath := configuredGGUFFile(content)
	if ggufPath == "" {
		return fmt.Errorf("the vllm section is missing; add one that names a Hugging Face snapshot, or set another backend_mode")
	}
	return fmt.Errorf("the vllm section is missing, so vLLM cannot load the GGUF file %q; %s, or add a vllm section and either %s or %s", portableBase(ggufPath), runGGUFElsewhere, nameGGUFInSection, useOriginalWeights)
}

func sectionDecodeError(err error) error {
	var mismatch *json.UnmarshalTypeError
	if errors.As(err, &mismatch) && mismatch.Field != "" {
		return fmt.Errorf("vllm.%s cannot be a %s: %w", mismatch.Field, mismatch.Value, err)
	}
	return fmt.Errorf("decode vLLM section: %w", err)
}

func configuredGGUFFile(content []byte) string {
	var fields struct {
		ModelParam json.RawMessage `json:"model_param"`
		Model      json.RawMessage `json:"model"`
	}
	if json.Unmarshal(content, &fields) != nil {
		return ""
	}
	for _, candidate := range append(textValues(fields.ModelParam), textValues(fields.Model)...) {
		if isGGUFFile(candidate) {
			return candidate
		}
	}
	return ""
}

func textValues(value json.RawMessage) []string {
	var single string
	if json.Unmarshal(value, &single) == nil {
		return []string{single}
	}
	var several []string
	if json.Unmarshal(value, &several) == nil {
		return several
	}
	return nil
}

func checkSnapshotWeights(snapshotPath string) error {
	entries, err := os.ReadDir(snapshotPath)
	if err != nil {
		return fmt.Errorf("read vllm.snapshot.path: %w", err)
	}
	ggufFile := ""
	for _, entry := range entries {
		if slices.Contains(snapshotWeightExtensions, strings.ToLower(filepath.Ext(entry.Name()))) {
			return nil
		}
		if isGGUFFile(entry.Name()) {
			ggufFile = entry.Name()
		}
	}
	if ggufFile != "" {
		return ggufSnapshotError(ggufFile)
	}
	return nil
}

func ggufSnapshotError(ggufPath string) error {
	return fmt.Errorf("vllm.snapshot.path leads to the GGUF file %q, which vLLM cannot load from there; %s, %s, or %s", portableBase(ggufPath), runGGUFElsewhere, nameGGUFInSection, useOriginalWeights)
}

func isGGUFFile(path string) bool {
	return strings.EqualFold(filepath.Ext(strings.TrimSpace(path)), ggufExtension)
}

func portableBase(path string) string {
	path = strings.TrimSpace(path)
	return path[strings.LastIndexAny(path, `/\`)+1:]
}
