package vllm

import "fmt"

const (
	FormatGGUFOtherDevice = "gguf_other_device"
	FormatGGUFNoSupport   = "gguf_no_support"
	FormatGGUFMisread     = "gguf_misread"
	FormatGGUFListed      = "gguf_listed"
	FormatGGUFOther       = "gguf_other"
	FormatPacked4Bit      = "awq_gptq"
	FormatFP8             = "fp8"
	FormatBitsAndBytes    = "bnb"

	runGGUFWithLlama = "Use llama.cpp or KoboldCpp for GGUF files."
)

type FormatAdvice struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

type FormatGuide struct {
	YourFile     *FormatAdvice  `json:"your_file,omitempty"`
	DownloadHint string         `json:"download_hint,omitempty"`
	Formats      []FormatAdvice `json:"formats"`
	RuleOfThumb  string         `json:"rule_of_thumb"`
}

func NewFormatGuide(ggufArchitecture string, device Device, loadsGGUF bool) FormatGuide {
	guide := FormatGuide{
		DownloadHint: device.downloadHint(),
		Formats: []FormatAdvice{
			{FormatGGUFListed, "GGUF, models on the plugin's list", ggufPluginModelNames() + ". NVIDIA only, experimental."},
			{FormatGGUFOther, "GGUF, other models", "May work on NVIDIA."},
			{FormatGGUFMisread, "GGUF, Llama or Mistral type", "Answers can be wrong in vLLM. " + runGGUFWithLlama},
			{FormatGGUFOtherDevice, "GGUF on CPU or AMD", "Not with the vLLM that this router installs. " + runGGUFWithLlama},
			{FormatPacked4Bit, "AWQ and GPTQ, 4-bit", "Need no plugin. NVIDIA, and CPU on amd64. Most AWQ versions on Hugging Face have AWQ in their name. Otherwise use the filter for AWQ or GPTQ there."},
			{FormatFP8, "FP8, 8-bit", "Needs no plugin. NVIDIA and AMD. About twice as large as 4-bit."},
			{FormatBitsAndBytes, "Names with bnb, 4-bit", "Not with this vLLM. They need another plugin."},
		},
		RuleOfThumb: "One user with a GGUF file: stay with llama.cpp or KoboldCpp. Many requests at the same time on NVIDIA: vLLM with an AWQ version.",
	}
	if ggufArchitecture != "" {
		advice := adviceForGGUF(ggufArchitecture, device, loadsGGUF)
		guide.YourFile = &advice
	}
	return guide
}

func adviceForGGUF(architecture string, device Device, loadsGGUF bool) FormatAdvice {
	switch listedName := ggufPluginModelName(architecture); {
	case device.Kind == DeviceCPU || device.Kind == DeviceROCm:
		return FormatAdvice{FormatGGUFOtherDevice, "GGUF, vLLM for " + device.Label(), "Not with this vLLM. " + runGGUFWithLlama}
	case !loadsGGUF:
		return FormatAdvice{FormatGGUFNoSupport, "GGUF", "This vLLM was installed without GGUF support. Install it again for NVIDIA, or use llama.cpp or KoboldCpp."}
	case misreadsGGUFWeightsOf(architecture):
		return FormatAdvice{FormatGGUFMisread, "GGUF, Llama or Mistral type", "May load in vLLM, but answers can be wrong. Better in llama.cpp or KoboldCpp."}
	case listedName != "":
		return FormatAdvice{FormatGGUFListed, "GGUF, " + listedName, "For vLLM on NVIDIA through the GGUF plugin. Experimental."}
	default:
		return FormatAdvice{FormatGGUFOther, fmt.Sprintf("GGUF, %q", architecture), "Not on the list of the GGUF plugin. It may work in vLLM on NVIDIA. Otherwise use llama.cpp or KoboldCpp."}
	}
}
