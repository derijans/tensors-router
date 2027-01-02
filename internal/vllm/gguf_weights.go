package vllm

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

type GGUFWeights struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

var (
	splitGGUFName      = regexp.MustCompile(`(?i)-\d{5}-of-\d{5}\.gguf$`)
	tokenizerFilenames = []string{"tokenizer.json", "tokenizer.model", "vocab.json"}
)

func (weights GGUFWeights) validate() error {
	if !isGGUFFile(weights.Path) || !validServeModelPath(weights.Path) || !validSHA256(weights.SHA256) {
		return fmt.Errorf("vllm.gguf needs the path of a .gguf file and its sha256")
	}
	if splitGGUFName.MatchString(weights.Path) {
		return fmt.Errorf("vllm.gguf names %q, one part of a split model; merge the parts into one file first", portableBase(weights.Path))
	}
	return nil
}

func validateGGUFModel(configuration VLLMModelConfig) error {
	if configuration.GGUF == nil {
		return nil
	}
	if err := configuration.GGUF.validate(); err != nil {
		return err
	}
	if configuration.Runner != "" && configuration.Runner != "generate" || !generatesPlainText(configuration.Task) {
		return fmt.Errorf("vllm.gguf works for text generation only, not for runner %q and task %q", configuration.Runner, configuration.Task)
	}
	if len(configuration.StaticAdapters) > 0 {
		return fmt.Errorf("vllm.gguf cannot be combined with static_adapters")
	}
	return nil
}

func generatesPlainText(task string) bool {
	task = normalizedTask(task)
	return task == "" || task != "multimodal" && ClassifyTask(task) == TaskFamilyGeneration
}

func checkGGUFModel(configuration VLLMModelConfig) error {
	if err := requireRegularFile(configuration.GGUF.Path); err != nil {
		return fmt.Errorf("read vllm.gguf.path: %w", err)
	}
	incompatibilities, err := GGUFIncompatibilities(configuration.GGUF.Path, configuration.Snapshot.Path)
	if err != nil {
		return err
	}
	if !snapshotHasTokenizer(configuration.Snapshot.Path) {
		return fmt.Errorf("vllm.snapshot.path needs the tokenizer of the original model, for example tokenizer.json")
	}
	if len(incompatibilities) > 0 && !configuration.AllowIncompatibleModel {
		return fmt.Errorf("%s; %s, %s, or set vllm.allow_incompatible_model to true to try it anyway", incompatibilityText(incompatibilities), runGGUFElsewhere, useOriginalWeights)
	}
	return nil
}

func overriddenIncompatibility(configuration VLLMModelConfig) string {
	if configuration.GGUF == nil || !configuration.AllowIncompatibleModel {
		return ""
	}
	incompatibilities, err := GGUFIncompatibilities(configuration.GGUF.Path, configuration.Snapshot.Path)
	if err != nil {
		return ""
	}
	return incompatibilityText(incompatibilities)
}

func (weights GGUFWeights) verify() error {
	info, err := os.Lstat(weights.Path)
	if err != nil {
		return err
	}
	digest, _, err := hashStableFile(weights.Path, info)
	if err != nil {
		return fmt.Errorf("verify GGUF file: %w", err)
	}
	if !equalSHA256(digest, weights.SHA256) {
		return fmt.Errorf("GGUF file %q does not match vllm.gguf.sha256", portableBase(weights.Path))
	}
	return nil
}

func snapshotHasTokenizer(snapshotPath string) bool {
	return slices.ContainsFunc(tokenizerFilenames, func(name string) bool {
		return requireRegularFile(filepath.Join(snapshotPath, name)) == nil
	})
}

func requireRegularFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%q is not a regular file", portableBase(path))
	}
	return nil
}
