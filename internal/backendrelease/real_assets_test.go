package backendrelease

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/hardware"
)

const (
	koboldRelease       = "koboldcpp-v1.127"
	llamaRelease        = "llama-server-b13656"
	koboldRolling       = "koboldcpp-rolling"
	sdRelease           = "sd-server-master-1288-addada6"
	sdReleaseWithCUDA   = "sd-server-master-1346-a70c685"
	whisperRelease      = "whisper-server-b5907"
	olderWhisperRelease = "whisper-server-b5130"
)

func realReleaseAssets(t *testing.T, release string) []Asset {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", "release-assets", release+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Fields(string(content))
	assets := make([]Asset, len(names))
	for index, name := range names {
		assets[index] = Asset{Name: name}
	}
	return assets
}

func cpuNode(os string, architecture string) Node {
	return Node{OS: os, Architecture: architecture, Accelerator: hardware.GPUBackendUnknown}
}

func cudaNode(os string, architecture string, driverVersion string) Node {
	return Node{OS: os, Architecture: architecture, Accelerator: hardware.GPUBackendCUDA, CUDAVersion: driverVersion}
}

func rocmNode(os string, architecture string, version string) Node {
	return Node{OS: os, Architecture: architecture, Accelerator: hardware.GPUBackendROCm, ROCmVersion: version}
}

func vulkanNode(os string, architecture string) Node {
	return Node{OS: os, Architecture: architecture, Accelerator: hardware.GPUBackendVulkan, VulkanAvailable: true}
}

func metalNode(architecture string) Node {
	return Node{OS: "darwin", Architecture: architecture, Accelerator: hardware.GPUBackendMetal}
}

func TestRealReleaseAssetsResolveForEveryPlatform(t *testing.T) {
	noFittingBuild := []string(nil)
	tests := []struct {
		name    string
		backend string
		release string
		node    Node
		want    []string
	}{
		{"kobold windows nvidia", backendkind.KoboldCPP, koboldRelease, cudaNode("windows", "amd64", "13.1"), []string{"koboldcpp.exe"}},
		{"kobold windows cpu", backendkind.KoboldCPP, koboldRelease, cpuNode("windows", "amd64"), []string{"koboldcpp-nocuda.exe"}},
		{"kobold windows vulkan", backendkind.KoboldCPP, koboldRelease, vulkanNode("windows", "amd64"), []string{"koboldcpp-nocuda.exe"}},
		{"kobold windows arm64", backendkind.KoboldCPP, koboldRelease, cpuNode("windows", "arm64"), noFittingBuild},
		{"kobold linux nvidia", backendkind.KoboldCPP, koboldRelease, cudaNode("linux", "amd64", "13.1"), []string{"koboldcpp-linux-x64"}},
		{"kobold linux cpu", backendkind.KoboldCPP, koboldRelease, cpuNode("linux", "amd64"), []string{"koboldcpp-linux-x64-nocuda"}},
		{"kobold linux rocm", backendkind.KoboldCPP, koboldRelease, rocmNode("linux", "amd64", ""), []string{"koboldcpp-linux-x64-nocuda"}},
		{"kobold linux arm64", backendkind.KoboldCPP, koboldRelease, cpuNode("linux", "arm64"), noFittingBuild},
		{"kobold rolling linux rocm", backendkind.KoboldCPP, koboldRolling, rocmNode("linux", "amd64", ""), []string{"koboldcpp-linux-x64-rocm"}},
		{"kobold rolling linux nvidia", backendkind.KoboldCPP, koboldRolling, cudaNode("linux", "amd64", "13.1"), []string{"koboldcpp-linux-x64"}},
		{"kobold rolling linux vulkan", backendkind.KoboldCPP, koboldRolling, vulkanNode("linux", "amd64"), []string{"koboldcpp-linux-x64-nocuda"}},
		{"kobold rolling windows arm64", backendkind.KoboldCPP, koboldRolling, cpuNode("windows", "arm64"), []string{"koboldcpp-arm64.exe"}},
		{"kobold rolling windows nvidia", backendkind.KoboldCPP, koboldRolling, cudaNode("windows", "amd64", "13.1"), []string{"koboldcpp.exe"}},
		{"kobold mac arm64", backendkind.KoboldCPP, koboldRelease, metalNode("arm64"), []string{"koboldcpp-mac-arm64"}},
		{"kobold mac amd64", backendkind.KoboldCPP, koboldRelease, metalNode("amd64"), noFittingBuild},

		{"llama windows cpu", backendkind.LlamaServer, llamaRelease, cpuNode("windows", "amd64"), []string{"llama-b13656-bin-win-cpu-x64.zip"}},
		{"llama windows arm64 cpu", backendkind.LlamaServer, llamaRelease, cpuNode("windows", "arm64"), []string{"llama-b13656-bin-win-cpu-arm64.zip"}},
		{"llama windows driver between builds", backendkind.LlamaServer, llamaRelease, cudaNode("windows", "amd64", "13.1"), []string{"llama-b13656-bin-win-cuda-12.4-x64.zip", "cudart-llama-bin-win-cuda-12.4-x64.zip"}},
		{"llama windows driver equal to newest build", backendkind.LlamaServer, llamaRelease, cudaNode("windows", "amd64", "13.5"), []string{"llama-b13656-bin-win-cuda-13.5-x64.zip", "cudart-llama-bin-win-cuda-13.5-x64.zip"}},
		{"llama windows driver newer than every build", backendkind.LlamaServer, llamaRelease, cudaNode("windows", "amd64", "14.0"), []string{"llama-b13656-bin-win-cuda-13.5-x64.zip", "cudart-llama-bin-win-cuda-13.5-x64.zip"}},
		{"llama windows driver older than every build", backendkind.LlamaServer, llamaRelease, cudaNode("windows", "amd64", "11.8"), noFittingBuild},
		{"llama windows driver version unknown", backendkind.LlamaServer, llamaRelease, cudaNode("windows", "amd64", ""), noFittingBuild},
		{"llama windows arm64 nvidia", backendkind.LlamaServer, llamaRelease, cudaNode("windows", "arm64", "13.5"), []string{"llama-b13656-bin-win-cuda-13.5-arm64.zip", "cudart-llama-bin-win-cuda-13.5-arm64.zip"}},
		{"llama windows arm64 driver older than its only build", backendkind.LlamaServer, llamaRelease, cudaNode("windows", "arm64", "13.1"), noFittingBuild},
		{"llama windows rocm same major version", backendkind.LlamaServer, llamaRelease, rocmNode("windows", "amd64", "10.2"), []string{"llama-b13656-bin-win-rocm-10.0-x64.zip"}},
		{"llama windows rocm other major version", backendkind.LlamaServer, llamaRelease, rocmNode("windows", "amd64", "7.2"), noFittingBuild},
		{"llama windows rocm version unknown", backendkind.LlamaServer, llamaRelease, rocmNode("windows", "amd64", ""), noFittingBuild},
		{"llama windows vulkan", backendkind.LlamaServer, llamaRelease, vulkanNode("windows", "amd64"), []string{"llama-b13656-bin-win-vulkan-x64.zip"}},
		{"llama windows arm64 vulkan", backendkind.LlamaServer, llamaRelease, vulkanNode("windows", "arm64"), []string{"llama-b13656-bin-win-vulkan-arm64.zip"}},
		{"llama linux cpu", backendkind.LlamaServer, llamaRelease, cpuNode("linux", "amd64"), []string{"llama-b13656-bin-ubuntu-x64.tar.gz"}},
		{"llama linux arm64 cpu", backendkind.LlamaServer, llamaRelease, cpuNode("linux", "arm64"), []string{"llama-b13656-bin-ubuntu-arm64.tar.gz"}},
		{"llama linux s390x cpu", backendkind.LlamaServer, llamaRelease, cpuNode("linux", "s390x"), []string{"llama-b13656-bin-ubuntu-s390x.tar.gz"}},
		{"llama linux nvidia", backendkind.LlamaServer, llamaRelease, cudaNode("linux", "amd64", "13.1"), []string{"llama-b13656-bin-ubuntu-cuda-12.8-x64.tar.gz", "cudart-llama-b13656-bin-ubuntu-cuda-12.8-x64.tar.gz"}},
		{"llama linux arm64 nvidia", backendkind.LlamaServer, llamaRelease, cudaNode("linux", "arm64", "13.6"), []string{"llama-b13656-bin-ubuntu-cuda-13.5-arm64.tar.gz", "cudart-llama-b13656-bin-ubuntu-cuda-13.5-arm64.tar.gz"}},
		{"llama linux vulkan", backendkind.LlamaServer, llamaRelease, vulkanNode("linux", "amd64"), []string{"llama-b13656-bin-ubuntu-vulkan-x64.tar.gz"}},
		{"llama linux rocm has no build", backendkind.LlamaServer, llamaRelease, rocmNode("linux", "amd64", "10.1"), noFittingBuild},
		{"llama mac arm64", backendkind.LlamaServer, llamaRelease, metalNode("arm64"), []string{"llama-b13656-bin-macos-arm64.tar.gz"}},
		{"llama mac amd64", backendkind.LlamaServer, llamaRelease, metalNode("amd64"), noFittingBuild},

		{"sd windows cpu", backendkind.SDServer, sdRelease, cpuNode("windows", "amd64"), []string{"sd-master-addada6-bin-win-cpu-x64.zip"}},
		{"sd windows nvidia", backendkind.SDServer, sdRelease, cudaNode("windows", "amd64", "13.1"), []string{"sd-master-addada6-bin-win-cuda12-x64.zip", "cudart-sd-bin-win-cu12-x64.zip"}},
		{"sd windows driver older than every build", backendkind.SDServer, sdRelease, cudaNode("windows", "amd64", "11.8"), noFittingBuild},
		{"sd windows rocm", backendkind.SDServer, sdRelease, rocmNode("windows", "amd64", "10.0"), []string{"sd-master-addada6-bin-win-rocm-10.1.0-x64.zip"}},
		{"sd windows vulkan", backendkind.SDServer, sdRelease, vulkanNode("windows", "amd64"), []string{"sd-master-addada6-bin-win-vulkan-x64.zip"}},
		{"sd windows arm64", backendkind.SDServer, sdRelease, cpuNode("windows", "arm64"), noFittingBuild},
		{"sd linux cpu", backendkind.SDServer, sdRelease, cpuNode("linux", "amd64"), []string{"sd-master-addada6-bin-Linux-Ubuntu-24.04-x86_64.zip"}},
		{"sd linux rocm", backendkind.SDServer, sdRelease, rocmNode("linux", "amd64", "10.1.0"), []string{"sd-master-addada6-bin-Linux-Ubuntu-24.04-x86_64-rocm-10.1.0.zip"}},
		{"sd linux vulkan", backendkind.SDServer, sdRelease, vulkanNode("linux", "amd64"), []string{"sd-master-addada6-bin-Linux-Ubuntu-24.04-x86_64-vulkan.zip"}},
		{"sd linux nvidia has no build", backendkind.SDServer, sdRelease, cudaNode("linux", "amd64", "13.5"), noFittingBuild},
		{"sd linux nvidia with the cuda libraries in the archive", backendkind.SDServer, sdReleaseWithCUDA, cudaNode("linux", "amd64", "13.5"), []string{"sd-master-a70c685-bin-Linux-Ubuntu-24.04-x86_64-cuda12.zip"}},
		{"sd windows nvidia next to a linux cuda build", backendkind.SDServer, sdReleaseWithCUDA, cudaNode("windows", "amd64", "12.0"), []string{"sd-master-a70c685-bin-win-cuda12-x64.zip", "cudart-sd-bin-win-cu12-x64.zip"}},
		{"sd linux arm64", backendkind.SDServer, sdRelease, cpuNode("linux", "arm64"), noFittingBuild},
		{"sd mac arm64", backendkind.SDServer, sdRelease, metalNode("arm64"), []string{"sd-master-addada6-bin-Darwin-macOS-26.7.3-arm64.zip"}},

		{"whisper windows cpu", backendkind.WhisperServer, whisperRelease, cpuNode("windows", "amd64"), []string{"whisper-bin-x64.zip"}},
		{"whisper windows 32 bit", backendkind.WhisperServer, whisperRelease, cpuNode("windows", "386"), []string{"whisper-bin-Win32.zip"}},
		{"whisper windows arm64 cpu", backendkind.WhisperServer, whisperRelease, cpuNode("windows", "arm64"), []string{"whisper-bin-win-cpu-arm64.zip"}},
		{"whisper windows nvidia", backendkind.WhisperServer, whisperRelease, cudaNode("windows", "amd64", "13.1"), []string{"whisper-bin-win-cuda-12.4.0-x64.zip"}},
		{"whisper windows older driver", backendkind.WhisperServer, whisperRelease, cudaNode("windows", "amd64", "12.0"), []string{"whisper-bin-win-cuda-11.8.0-x64.zip"}},
		{"whisper windows arm64 nvidia", backendkind.WhisperServer, whisperRelease, cudaNode("windows", "arm64", "13.5"), []string{"whisper-bin-win-cuda-13.5-arm64.zip"}},
		{"whisper windows nvidia before the rename", backendkind.WhisperServer, olderWhisperRelease, cudaNode("windows", "amd64", "13.1"), []string{"whisper-cublas-12.4.0-bin-x64.zip"}},
		{"whisper windows cpu before the rename", backendkind.WhisperServer, olderWhisperRelease, cpuNode("windows", "amd64"), []string{"whisper-bin-x64.zip"}},
		{"whisper windows vulkan has no build", backendkind.WhisperServer, whisperRelease, vulkanNode("windows", "amd64"), noFittingBuild},
		{"whisper linux cpu", backendkind.WhisperServer, whisperRelease, cpuNode("linux", "amd64"), []string{"whisper-bin-ubuntu-x64.tar.gz"}},
		{"whisper linux arm64 cpu", backendkind.WhisperServer, whisperRelease, cpuNode("linux", "arm64"), []string{"whisper-bin-ubuntu-arm64.tar.gz"}},
		{"whisper linux nvidia has no build", backendkind.WhisperServer, whisperRelease, cudaNode("linux", "amd64", "13.5"), noFittingBuild},
		{"whisper mac has no server build", backendkind.WhisperServer, whisperRelease, metalNode("arm64"), noFittingBuild},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			release := Release{ID: "release", Assets: realReleaseAssets(t, test.release)}
			resolved, err := ResolveRelease([]Release{release}, ReleaseRequest{BackendID: test.backend, Node: test.node})
			var got []string
			for _, payload := range resolved.Payloads {
				got = append(got, payload.Name)
			}
			if !slices.Equal(got, test.want) {
				t.Fatalf("resolved %q, want %q (error: %v)", got, test.want, err)
			}
			if (err == nil) != (test.want != nil) {
				t.Fatalf("resolved %q with error %v", got, err)
			}
		})
	}
}
