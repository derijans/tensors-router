package vllm

import (
	"strings"
	"testing"
)

var allDevices = []Device{{DeviceCUDA, "amd64"}, {DeviceROCm, "amd64"}, {DeviceCPU, "amd64"}, {DeviceCPU, "arm64"}}

func TestFormatGuideAgreesWithTheCompatibilityCheck(t *testing.T) {
	architectures := append(GGUFArchitecturesWithMisreadWeights(), "glm4")
	for _, model := range ggufPluginModels {
		architectures = append(architectures, model.architecture)
	}
	for _, architecture := range architectures {
		refused := len(GGUFArchitectureIncompatibilities(architecture)) > 0
		if refused && ggufPluginModelName(architecture) != "" {
			t.Errorf("%s is refused and on the list of the plugin", architecture)
		}
		advice := NewFormatGuide(architecture, Device{DeviceCUDA, "amd64"}, true).YourFile
		if (advice.ID == FormatGGUFMisread) != refused {
			t.Errorf("%s: the check refuses it: %v, the guide says %q", architecture, refused, advice.ID)
		}
	}
}

func TestFormatGuideShowsTheCaseOfTheUser(t *testing.T) {
	for _, test := range []struct {
		architecture string
		device       Device
		loadsGGUF    bool
		want         string
		hint         string
	}{
		{"llama", Device{DeviceCPU, "amd64"}, false, FormatGGUFOtherDevice, "AWQ or GPTQ"},
		{"qwen3", Device{DeviceROCm, "amd64"}, false, FormatGGUFOtherDevice, "FP8"},
		{"qwen3", Device{DeviceCUDA, "amd64"}, false, FormatGGUFNoSupport, "AWQ or GPTQ"},
		{"llama", Device{DeviceCUDA, "amd64"}, true, FormatGGUFMisread, "AWQ or GPTQ"},
		{"qwen3", Device{DeviceCUDA, "amd64"}, true, FormatGGUFListed, "AWQ or GPTQ"},
		{"glm4", Device{DeviceCUDA, "amd64"}, true, FormatGGUFOther, "AWQ or GPTQ"},
		{"qwen3", Device{DeviceCPU, "arm64"}, false, FormatGGUFOtherDevice, "original model"},
	} {
		guide := NewFormatGuide(test.architecture, test.device, test.loadsGGUF)
		if guide.YourFile.ID != test.want || !strings.Contains(guide.DownloadHint, test.hint) {
			t.Errorf("%s on %v: case %q, hint %q", test.architecture, test.device, guide.YourFile.ID, guide.DownloadHint)
		}
	}
}

func TestRepositoryFormatsRunWhereVLLMDocumentsThem(t *testing.T) {
	for _, test := range []struct {
		method, compression string
		runs                []bool
	}{
		{"", "", []bool{true, true, true, true}},
		{"awq", "", []bool{true, false, true, false}},
		{"gptq", "", []bool{true, false, true, false}},
		{"fp8", "", []bool{true, true, false, false}},
		{"compressed-tensors", "float-quantized", []bool{true, true, false, false}},
		{"compressed-tensors", "pack-quantized", []bool{true, false, false, false}},
		{"compressed-tensors", "int-quantized", []bool{true, false, true, false}},
		{"modelopt", "", []bool{true, false, false, false}},
		{"bitsandbytes", "", []bool{false, false, false, false}},
		{"mlx", "", []bool{false, false, false, false}},
		{"brand-new", "", []bool{true, true, true, true}},
	} {
		for index, device := range allDevices {
			reason := RepositoryFormatOf(test.method, test.compression).Incompatibility(device)
			if (reason == "") != test.runs[index] {
				t.Errorf("%s %s on %s: %q", test.method, test.compression, device.describe(), reason)
			}
		}
	}
}

func TestGuideAdvisesOnlyFormatsThatRunOnTheDevice(t *testing.T) {
	for _, device := range allDevices {
		hint := device.downloadHint()
		for word, method := range map[string]string{"AWQ": "awq", "GPTQ": "gptq", "FP8": "fp8"} {
			if strings.Contains(hint, word) && RepositoryFormatOf(method, "").Incompatibility(device) != "" {
				t.Errorf("%s: the guide recommends %s, which does not run there", device.describe(), word)
			}
		}
	}
}
