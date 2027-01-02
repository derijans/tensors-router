package vllm

import (
	"fmt"
	"slices"
	"strings"
)

const (
	DeviceCUDA = "cuda"
	DeviceROCm = "rocm"
	DeviceCPU  = "cpu"

	architectureAMD64 = "amd64"
)

type Device struct {
	Kind         string
	Architecture string
}

func (device Device) Label() string {
	switch device.Kind {
	case DeviceCUDA:
		return "NVIDIA"
	case DeviceROCm:
		return "AMD"
	case DeviceCPU:
		return "CPU"
	default:
		return ""
	}
}

func (device Device) isAMD64CPU() bool {
	return device.Kind == DeviceCPU && device.Architecture == architectureAMD64
}

type RepositoryFormat struct {
	Name  string
	runs  func(Device) bool
	never string
}

func everywhere(Device) bool           { return true }
func onNVIDIA(device Device) bool      { return device.Kind == DeviceCUDA }
func onAnyGPU(device Device) bool      { return device.Kind == DeviceCUDA || device.Kind == DeviceROCm }
func onNVIDIAAndPC(device Device) bool { return onNVIDIA(device) || device.isAMD64CPU() }

var (
	originalFormat   = RepositoryFormat{Name: "Original", runs: everywhere}
	fp8Format        = RepositoryFormat{Name: "8-bit FP8", runs: onAnyGPU}
	repositoryFormat = map[string]RepositoryFormat{
		"awq":          {Name: "4-bit AWQ", runs: onNVIDIAAndPC},
		"gptq":         {Name: "4-bit GPTQ", runs: onNVIDIAAndPC},
		"fp8":          fp8Format,
		"modelopt":     {Name: "NVIDIA ModelOpt", runs: onNVIDIA},
		"bitsandbytes": {Name: "bitsandbytes (bnb)", never: "bnb models need a plugin that is not installed"},
		"mlx":          {Name: "MLX", never: "MLX models are made for Apple computers"},
	}
	compressedTensorsFormat = map[string]RepositoryFormat{
		"pack-quantized":       {Name: "4-bit compressed-tensors", runs: onNVIDIA},
		"float-quantized":      fp8Format,
		"int-quantized":        {Name: "8-bit INT8", runs: onNVIDIAAndPC},
		"nvfp4-pack-quantized": {Name: "4-bit NVFP4", runs: onNVIDIA},
	}
)

func RepositoryFormatOf(quantizationMethod string, compressionFormat string) RepositoryFormat {
	method := strings.ToLower(strings.TrimSpace(quantizationMethod))
	if method == "" {
		return originalFormat
	}
	known, found := repositoryFormat[method]
	if method == "compressed-tensors" {
		known, found = compressedTensorsFormat[strings.ToLower(strings.TrimSpace(compressionFormat))]
	}
	if !found {
		return RepositoryFormat{Name: strings.TrimSpace(quantizationMethod + " " + compressionFormat), runs: everywhere}
	}
	return known
}

func (format RepositoryFormat) Incompatibility(device Device) string {
	switch {
	case format.never != "":
		return format.never
	case device.Label() == "" || format.runs(device):
		return ""
	default:
		return strings.TrimSpace(fmt.Sprintf("%s does not run with vLLM for %s. %s", format.Name, device.describe(), device.downloadHint()))
	}
}

func (device Device) describe() string {
	if device.Kind == DeviceCPU && device.Architecture != "" {
		return fmt.Sprintf("%s on %s", device.Label(), device.Architecture)
	}
	return device.Label()
}

func (device Device) downloadHint() string {
	switch {
	case device.Kind == DeviceROCm:
		return "Look for an FP8 version of the model. It is 8-bit and needs no plugin."
	case onNVIDIAAndPC(device):
		return "Look for an AWQ or GPTQ version of the model. Both are 4-bit and need no plugin."
	case device.Kind == DeviceCPU:
		return "Use the original model with vLLM, or a GGUF file with llama.cpp or KoboldCpp."
	default:
		return ""
	}
}

func GGUFArchitecturesWithMisreadWeights() []string {
	return []string{"llama"}
}

func misreadsGGUFWeightsOf(architecture string) bool {
	return slices.Contains(GGUFArchitecturesWithMisreadWeights(), architecture)
}

var ggufPluginModels = []struct {
	architecture string
	name         string
}{
	{"qwen2", "Qwen 2.5"}, {"qwen3", "Qwen 3"}, {"gemma3", "Gemma 3"}, {"phi3", "Phi 3.5"},
	{"gpt2", "GPT-2"}, {"stablelm", "StableLM"}, {"olmoe", "OLMoE"},
}

func ggufPluginModelName(architecture string) string {
	for _, model := range ggufPluginModels {
		if model.architecture == architecture {
			return model.name
		}
	}
	return ""
}

func ggufPluginModelNames() string {
	names := make([]string, 0, len(ggufPluginModels))
	for _, model := range ggufPluginModels {
		names = append(names, model.name)
	}
	return strings.Join(names, ", ")
}
