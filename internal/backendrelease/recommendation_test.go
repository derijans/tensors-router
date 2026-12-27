package backendrelease

import (
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/backendkind"
)

func recommendFrom(backendID string, node Node, assetNames ...string) Recommendation {
	return Recommend(backendID, DescribeAssets(backendID, assetNames), node)
}

func realReleaseNames(t *testing.T, release string) []string {
	t.Helper()
	return assetNames(realReleaseAssets(t, release))
}

func TestRealReleaseAssetsAreUnderstoodOrListed(t *testing.T) {
	tests := []struct {
		backend      string
		release      string
		unrecognized []string
		manualOnly   []string
	}{
		{backendkind.KoboldCPP, koboldRelease, nil, []string{"koboldcpp-linux-x64-oldpc", "koboldcpp-oldpc.exe"}},
		{backendkind.LlamaServer, llamaRelease, []string{"llama-b13656-ui.tar.gz", "llama-b13656-xcframework.zip"}, []string{
			"llama-b13656-bin-android-arm64-snapdragon.tar.gz",
			"llama-b13656-bin-linux-arm64-snapdragon.tar.gz",
			"llama-b13656-bin-ubuntu-26.04-s390x.tar.gz",
			"llama-b13656-bin-ubuntu-sycl-fp16-x64.tar.gz",
			"llama-b13656-bin-ubuntu-sycl-fp32-x64.tar.gz",
			"llama-b13656-bin-win-opencl-adreno-arm64.zip",
		}},
		{backendkind.KoboldCPP, koboldRolling, nil, []string{"koboldcpp-linux-x64-oldpc", "koboldcpp-oldpc.exe"}},
		{backendkind.SDServer, sdRelease, nil, nil},
		{backendkind.SDServer, sdReleaseWithCUDA, nil, nil},
		{backendkind.WhisperServer, whisperRelease, []string{"whisper-b5907-xcframework.zip"}, []string{"whisper-bin-win-opencl-adreno-arm64.zip", "whisper-blas-bin-Win32.zip", "whisper-blas-bin-x64.zip"}},
		{backendkind.WhisperServer, olderWhisperRelease, []string{"whisper-b5130-xcframework.zip"}, []string{"whisper-bin-win-opencl-adreno-arm64.zip", "whisper-blas-bin-Win32.zip", "whisper-blas-bin-x64.zip"}},
	}
	for _, test := range tests {
		t.Run(test.release, func(t *testing.T) {
			catalog := DescribeAssets(test.backend, realReleaseNames(t, test.release))
			if !slices.Equal(catalog.Unrecognized, test.unrecognized) {
				t.Errorf("unrecognized %q, want %q", catalog.Unrecognized, test.unrecognized)
			}
			var manualOnly []string
			for _, build := range catalog.Builds {
				if build.ManualOnly {
					manualOnly = append(manualOnly, build.AssetName)
				}
				if build.CompanionMissing {
					t.Errorf("%s has no CUDA runtime archive", build.AssetName)
				}
			}
			slices.Sort(manualOnly)
			if !slices.Equal(manualOnly, test.manualOnly) {
				t.Errorf("manual builds %q, want %q", manualOnly, test.manualOnly)
			}
		})
	}
}

func TestUnknownNamePartsKeepABuildFromBeingChosen(t *testing.T) {
	recommendation := recommendFrom(backendkind.LlamaServer, cpuNode("windows", "amd64"), "llama-b1-bin-win-cpu-avx10-x64.zip", "llama-b1-bin-win-npu-x64.zip")
	if recommendation.Build != nil {
		t.Fatalf("recommended %s", recommendation.Build.AssetName)
	}
}

func TestFallbackExplainsWhyTheGPUBuildDoesNotFit(t *testing.T) {
	withVulkan := func(node Node) Node {
		node.VulkanAvailable = true
		return node
	}
	tests := []struct {
		name    string
		backend string
		release string
		node    Node
		build   string
		reason  string
	}{
		{"kobold rocm build missing", backendkind.KoboldCPP, koboldRelease, rocmNode("linux", "amd64", "10.1"), "koboldcpp-linux-x64-nocuda", "no build with ROCm"},
		{"old driver", backendkind.LlamaServer, llamaRelease, cudaNode("windows", "amd64", "11.8"), "llama-b13656-bin-win-cpu-x64.zip", "supports CUDA 11.8"},
		{"old driver with vulkan", backendkind.LlamaServer, llamaRelease, withVulkan(cudaNode("windows", "amd64", "11.8")), "llama-b13656-bin-win-vulkan-x64.zip", "supports CUDA 11.8"},
		{"other rocm version", backendkind.LlamaServer, llamaRelease, rocmNode("windows", "amd64", "7.2"), "llama-b13656-bin-win-cpu-x64.zip", "installed ROCm 7"},
		{"rocm build missing while the version is unknown", backendkind.LlamaServer, llamaRelease, withVulkan(rocmNode("linux", "amd64", "")), "llama-b13656-bin-ubuntu-vulkan-x64.tar.gz", "no ROCm build"},
		{"cuda build missing", backendkind.SDServer, sdRelease, cudaNode("linux", "amd64", "13.5"), "sd-master-addada6-bin-Linux-Ubuntu-24.04-x86_64.zip", "no CUDA build"},
		{"vulkan detected but not built", backendkind.WhisperServer, whisperRelease, vulkanNode("windows", "amd64"), "whisper-bin-x64.zip", "no Vulkan build"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recommendation := recommendFrom(test.backend, test.node, realReleaseNames(t, test.release)...)
			if recommendation.Build == nil || recommendation.Build.AssetName != test.build || !recommendation.Fallback || !strings.Contains(recommendation.Reason, test.reason) {
				t.Fatalf("got %+v, want fallback %s because %q", recommendation, test.build, test.reason)
			}
		})
	}
}

func TestUndetectedRuntimeVersionLeavesTheChoiceToTheUser(t *testing.T) {
	names := realReleaseNames(t, llamaRelease)
	for _, node := range []Node{cudaNode("windows", "amd64", ""), rocmNode("windows", "amd64", "")} {
		recommendation := recommendFrom(backendkind.LlamaServer, node, names...)
		if recommendation.Build != nil || !recommendation.NeedsChoice || recommendation.Reason == "" {
			t.Fatalf("%s: got %+v, want no build and a reason", node.Accelerator, recommendation)
		}
	}
}

func TestPlatformWithoutAnyBuildIsReported(t *testing.T) {
	recommendation := recommendFrom(backendkind.WhisperServer, metalNode("arm64"), realReleaseNames(t, whisperRelease)...)
	if recommendation.Build != nil || !strings.Contains(recommendation.Reason, "no official build for this platform") {
		t.Fatalf("got %+v", recommendation)
	}
}

func TestCUDABuildWithoutItsRuntimeArchiveIsNotChosen(t *testing.T) {
	recommendation := recommendFrom(backendkind.LlamaServer, cudaNode("windows", "amd64", "13.5"),
		"llama-b1-bin-win-cuda-13.5-x64.zip", "llama-b1-bin-win-cuda-12.4-x64.zip", "cudart-llama-bin-win-cuda-12.4-x64.zip", "cudart-llama-bin-win-cuda-13.5-arm64.zip")
	if recommendation.Build == nil || recommendation.Build.AssetName != "llama-b1-bin-win-cuda-12.4-x64.zip" {
		t.Fatalf("got %+v, want the build whose runtime archive exists for this CPU", recommendation)
	}
}

func TestEquallyFittingBuildsAreNotGuessedBetween(t *testing.T) {
	recommendation := recommendFrom(backendkind.SDServer, cpuNode("linux", "amd64"), "sd-master-1-bin-Linux-Ubuntu-24.04-x86_64.zip", "sd-master-1-bin-Linux-Ubuntu-26.04-x86_64.zip")
	if recommendation.Build != nil || !recommendation.NeedsChoice {
		t.Fatalf("got %+v, want the user to choose", recommendation)
	}
}
