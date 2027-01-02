package vllmconversion

import (
	"testing"

	"tensors-router/internal/downloader"
	"tensors-router/internal/vllm"
	"tensors-router/internal/vllmmodelfiles"
)

func TestRepositoriesAreJudgedByTheirFiles(t *testing.T) {
	complete := []downloader.File{{Path: "config.json", Size: 10}, {Path: "tokenizer.json", Size: 20}}
	with := func(files ...downloader.File) []downloader.File {
		return append(append([]downloader.File{}, complete...), files...)
	}
	nvidia := vllm.Device{Kind: vllm.DeviceCUDA, Architecture: "amd64"}
	for name, test := range map[string]struct {
		files     []downloader.File
		blocker   string
		weights   int64
		duplicate int64
	}{
		"ordinary model":       {files: with(downloader.File{Path: "model.safetensors", Size: 100}), weights: 100},
		"weights stored twice": {files: with(downloader.File{Path: "model-00001-of-00001.safetensors", Size: 100}, downloader.File{Path: "consolidated.safetensors", Size: 99}, downloader.File{Path: "original/a.pth", Size: 98}), weights: 100, duplicate: 197},
		"only GGUF":            {files: with(downloader.File{Path: "model-Q4_K_M.gguf", Size: 50}), blocker: "only_gguf"},
		"only pickle files":    {files: with(downloader.File{Path: "pytorch_model.bin", Size: 50}), blocker: "no_safetensors"},
		"no tokenizer":         {files: []downloader.File{{Path: "config.json", Size: 1}, {Path: "model.safetensors", Size: 100}}, weights: 100, blocker: "incomplete_repository"},
	} {
		judged := JudgeRepository(test.files, vllmmodelfiles.Facts{}, nvidia)
		blocker := ""
		if len(judged.Blockers) > 0 {
			blocker = judged.Blockers[0].Code
		}
		if blocker != test.blocker || judged.WeightBytes != test.weights || judged.DuplicateBytes != test.duplicate {
			t.Errorf("%s: blocker %q, weights %d, second copy %d", name, blocker, judged.WeightBytes, judged.DuplicateBytes)
		}
	}
}
