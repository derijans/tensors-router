package vllmconversion

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"tensors-router/internal/downloader"
	"tensors-router/internal/vllm"
	"tensors-router/internal/vllmmodelfiles"
)

const (
	ProblemOfModel    = "model"
	ProblemOfNode     = "node"
	ProblemOfSettings = "match"

	IncompatiblePrefix = "incompatible model: "
)

type Problem struct {
	Code    string `json:"code"`
	Kind    string `json:"kind,omitempty"`
	Message string `json:"message"`
}

type Repository struct {
	Format         string
	TotalBytes     int64
	WeightBytes    int64
	DuplicateBytes int64
	Incompatible   []Problem
	Blockers       []Problem
}

func JudgeRepository(files []downloader.File, facts vllmmodelfiles.Facts, device vllm.Device) Repository {
	var repository Repository
	names := make([]string, 0, len(files))
	hasGGUF := false
	for _, file := range files {
		names = append(names, file.Path)
		repository.TotalBytes += file.Size
		hasGGUF = hasGGUF || strings.EqualFold(path.Ext(file.Path), ".gguf")
		if isServedWeightFile(file.Path) {
			repository.WeightBytes += file.Size
		}
	}
	if repository.WeightBytes > 0 {
		for _, file := range files {
			if isSecondCopyOfWeights(file.Path) {
				repository.DuplicateBytes += file.Size
			}
		}
	}
	repository.Blockers = repositoryBlockers(names, repository.WeightBytes > 0, hasGGUF)
	format := vllm.RepositoryFormatOf(facts.QuantizationMethod, facts.CompressionFormat)
	repository.Format = format.Name
	if reason := format.Incompatibility(device); reason != "" {
		repository.Incompatible = append(repository.Incompatible, Problem{Code: "format_does_not_run", Kind: ProblemOfModel, Message: IncompatiblePrefix + reason})
	}
	return repository
}

func repositoryBlockers(names []string, hasWeights bool, hasGGUF bool) []Problem {
	switch {
	case !hasWeights && hasGGUF:
		return []Problem{{Code: "only_gguf", Message: "This repository has only GGUF files. Download the one you need on the Downloads tab and use it as an existing model file."}}
	case !hasWeights:
		return []Problem{{Code: "no_safetensors", Message: "This repository has no model in the safetensors format."}}
	}
	if missing := vllmmodelfiles.MissingParts(names); len(missing) > 0 {
		return []Problem{{Code: "incomplete_repository", Message: fmt.Sprintf("This repository is not complete. Missing: %s.", strings.Join(missing, ", "))}}
	}
	return nil
}

func isServedWeightFile(name string) bool {
	return !strings.Contains(name, "/") && strings.HasSuffix(name, ".safetensors") && !strings.HasPrefix(name, "consolidated")
}

func isSecondCopyOfWeights(name string) bool {
	weightExtensions := []string{".safetensors", ".bin", ".pth", ".pt", ".gguf"}
	return slices.Contains(weightExtensions, strings.ToLower(path.Ext(name))) && !isServedWeightFile(name)
}
