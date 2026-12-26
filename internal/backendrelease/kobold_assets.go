package backendrelease

import (
	"strings"

	"tensors-router/internal/hardware"
)

const (
	koboldWithoutCUDA = "nocuda"
	koboldForOldCPUs  = "oldpc"
)

func parseKoboldAsset(assetName string) (parsedAsset, bool) {
	stem, isWindowsProgram := strings.CutSuffix(strings.ToLower(assetName), ".exe")
	reader := readNameParts(stem)
	if reader.take("koboldcpp") == "" {
		return parsedAsset{}, false
	}
	build := Build{AssetName: assetName}
	if isWindowsProgram {
		build.OS, build.Architecture = "windows", "amd64"
	} else {
		build.OS, build.Architecture = reader.takeOperatingSystem(), reader.takeArchitecture()
	}
	build.Variant = reader.take(koboldWithoutCUDA, koboldForOldCPUs)
	build.ManualOnly = build.Variant == koboldForOldCPUs
	build.Accelerator = koboldAccelerator(build)
	if !reader.finished() || build.OS == "" || build.Architecture == "" {
		return parsedAsset{}, false
	}
	return parsedAsset{build: build}, true
}

func koboldAccelerator(build Build) string {
	switch {
	case build.OS == "darwin":
		return hardware.GPUBackendMetal
	case build.Variant == koboldWithoutCUDA:
		return hardware.GPUBackendVulkan
	default:
		return hardware.GPUBackendCUDA
	}
}

func recommendKoboldBuild(candidates []Build, node Node) Recommendation {
	wanted := hardware.GPUBackendVulkan
	switch {
	case node.OS == "darwin":
		wanted = hardware.GPUBackendMetal
	case node.Accelerator == hardware.GPUBackendCUDA:
		wanted = hardware.GPUBackendCUDA
	}
	if fitting := buildsFor(candidates, wanted); len(fitting) > 0 {
		return chooseOnly(fitting)
	}
	if wanted == hardware.GPUBackendCUDA {
		return chooseOnly(candidates).asFallback("this release has no build with CUDA; the nocuda build uses the GPU through Vulkan")
	}
	fullBuild := chooseOnly(candidates).asFallback("this release has no nocuda build; the full build also runs without an NVIDIA GPU")
	fullBuild.SuitsNode = fullBuild.Build != nil
	return fullBuild
}
