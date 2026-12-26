package hardware

import (
	"context"
	"errors"
	"io/fs"
	"runtime"
	"strings"
	"testing"
)

const (
	rocminfoOutput = "ROCk module is loaded\nHSA System Attributes\nRuntime Version:         1.18\nRuntime Ext Version:     1.11\n"
	amdSMIOutput   = "AMDSMI Tool: 26.2.1+fc0010cf6a | AMDSMI Library version: 26.2.1 | ROCm version: 7.2.0 | amdgpu version: 6.16.13 | amd_hsmp version: N/A\n"
	vulkanSummary  = "Devices:\n========\nGPU0:\n\tapiVersion         = 1.4.312\n\tdeviceType         = PHYSICAL_DEVICE_TYPE_DISCRETE_GPU\n\tdeviceName         = NVIDIA GeForce RTX 4090\n"
	softwareVulkan = "Devices:\n========\nGPU0:\n\tapiVersion         = 1.4.305\n\tdeviceType         = PHYSICAL_DEVICE_TYPE_CPU\n\tdeviceName         = llvmpipe (LLVM 19.1.7, 256 bits)\n"
)

type installedTools struct {
	outputs map[string]string
	files   map[string]string
	runs    map[string]int
}

func (tools installedTools) detector() Detector {
	return Detector{
		LookPath: func(name string) (string, error) {
			for command := range tools.outputs {
				if strings.Fields(command)[0] == name {
					return name, nil
				}
			}
			return "", errors.New("not installed")
		},
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			command := strings.Join(append([]string{name}, args...), " ")
			if tools.runs != nil {
				tools.runs[command]++
			}
			output, known := tools.outputs[command]
			if !known {
				return nil, errors.New("unknown option")
			}
			return []byte(output), nil
		},
		ReadFile: func(path string) ([]byte, error) {
			content, exists := tools.files[path]
			if !exists {
				return nil, fs.ErrNotExist
			}
			return []byte(content), nil
		},
	}
}

func skipWhereMetalIsAssumed(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "darwin" {
		t.Skip("darwin reports metal before probing command line tools")
	}
}

func TestROCmReleaseIsNotTheHSARuntimeVersion(t *testing.T) {
	skipWhereMetalIsAssumed(t)
	tests := []struct {
		name       string
		configured string
		tools      installedTools
		want       string
	}{
		{"release file next to rocm-smi", "", installedTools{outputs: map[string]string{"rocm-smi --showid": "GPU[0]\t\t: Device Name: MI300X\n"}, files: map[string]string{"/opt/rocm/.info/version": "7.2.0-43\n"}}, "7.2.0"},
		{"release file of the core layout", "", installedTools{outputs: map[string]string{"rocminfo": rocminfoOutput}, files: map[string]string{"/opt/rocm/core/.info/version": "10.2.0-12\n"}}, "10.2.0"},
		{"configured location comes first", "/srv/rocm", installedTools{outputs: map[string]string{"rocminfo": rocminfoOutput}, files: map[string]string{"/srv/rocm/.info/version": "10.1.0\n", "/opt/rocm/.info/version": "6.4.1-83\n"}}, "10.1.0"},
		{"amd-smi without a release file", "", installedTools{outputs: map[string]string{"rocminfo": rocminfoOutput, "amd-smi version": amdSMIOutput}}, "7.2.0"},
		{"amd-smi that does not know it", "", installedTools{outputs: map[string]string{"rocminfo": rocminfoOutput, "amd-smi version": strings.Replace(amdSMIOutput, "7.2.0", "N/A", 1)}}, ""},
		{"only rocminfo", "", installedTools{outputs: map[string]string{"rocminfo": rocminfoOutput}}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(rocmLocationVariable, test.configured)
			info := Detect(t.Context(), test.tools.detector())
			if info.GPUBackend != GPUBackendROCm || info.ROCmVersion != test.want {
				t.Fatalf("detected %s %q, want ROCm %q", info.GPUBackend, info.ROCmVersion, test.want)
			}
		})
	}
}

func TestVulkanIsDetectedNextToAnotherGPUBackend(t *testing.T) {
	skipWhereMetalIsAssumed(t)
	t.Setenv(rocmLocationVariable, "")
	tests := []struct {
		name       string
		outputs    map[string]string
		gpuBackend string
		want       bool
	}{
		{"nvidia with vulkan", map[string]string{"nvidia-smi -L": "GPU 0: RTX\n", "vulkaninfo --summary": vulkanSummary}, GPUBackendCUDA, true},
		{"rocm with vulkan", map[string]string{"rocminfo": rocminfoOutput, "vulkaninfo --summary": vulkanSummary}, GPUBackendROCm, true},
		{"nvidia with software rendering only", map[string]string{"nvidia-smi -L": "GPU 0: RTX\n", "vulkaninfo --summary": softwareVulkan}, GPUBackendCUDA, false},
		{"nvidia without vulkan", map[string]string{"nvidia-smi -L": "GPU 0: RTX\n"}, GPUBackendCUDA, false},
		{"vulkan only", map[string]string{"vulkaninfo --summary": vulkanSummary}, GPUBackendVulkan, true},
		{"software rendering only", map[string]string{"vulkaninfo --summary": softwareVulkan}, GPUBackendUnknown, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			info := Detect(t.Context(), installedTools{outputs: test.outputs}.detector())
			if info.GPUBackend != test.gpuBackend || info.VulkanAvailable != test.want {
				t.Fatalf("detected %s with vulkan %t, want %s with %t", info.GPUBackend, info.VulkanAvailable, test.gpuBackend, test.want)
			}
		})
	}
}

func TestSlowRuntimeProbesAreNotRepeatedWithEveryRefresh(t *testing.T) {
	skipWhereMetalIsAssumed(t)
	tools := installedTools{outputs: map[string]string{"nvidia-smi -L": "GPU 0: RTX\n", "vulkaninfo --summary": vulkanSummary}, runs: map[string]int{}}
	cache := &Cache{detector: tools.detector()}
	for range 3 {
		if info := cache.Info(t.Context()); !info.VulkanAvailable {
			t.Fatal("vulkan was not reported")
		}
	}
	if tools.runs["nvidia-smi -L"] != 3 || tools.runs["vulkaninfo --summary"] != 1 {
		t.Fatalf("probe runs = %v, want the GPU probed three times and Vulkan once", tools.runs)
	}
}
