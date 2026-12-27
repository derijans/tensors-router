package backendrelease

import (
	"strings"

	"tensors-router/internal/hardware"
)

const (
	koboldWithoutCUDA = "nocuda"
	koboldForOldCPUs  = "oldpc"
	koboldWithROCm    = "rocm"
)

func parseKoboldAsset(assetName string) (parsedAsset, bool) {
	stem, isWindowsProgram := strings.CutSuffix(strings.ToLower(assetName), ".exe")
	reader := readNameParts(stem)
	if reader.take("koboldcpp") == "" {
		return parsedAsset{}, false
	}
	build := Build{AssetName: assetName}
	if isWindowsProgram {
		build.OS, build.Architecture = "windows", reader.takeArchitecture()
		if build.Architecture == "" {
			build.Architecture = "amd64"
		}
	} else {
		build.OS, build.Architecture = reader.takeOperatingSystem(), reader.takeArchitecture()
	}
	flavor := reader.take(koboldWithoutCUDA, koboldForOldCPUs, koboldWithROCm)
	build.Accelerator = koboldAccelerator(build, flavor)
	build.ManualOnly = flavor == koboldForOldCPUs
	if flavor != koboldWithROCm {
		build.Variant = flavor
	}
	if !reader.finished() || build.OS == "" || build.Architecture == "" {
		return parsedAsset{}, false
	}
	return parsedAsset{build: build}, true
}

func koboldAccelerator(build Build, flavor string) string {
	isWindowsOnARM := build.OS == "windows" && build.Architecture == "arm64"
	switch {
	case build.OS == "darwin":
		return hardware.GPUBackendMetal
	case flavor == koboldWithROCm:
		return hardware.GPUBackendROCm
	case flavor == koboldWithoutCUDA || isWindowsOnARM:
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
	case node.Accelerator == hardware.GPUBackendCUDA, node.Accelerator == hardware.GPUBackendROCm:
		wanted = node.Accelerator
	}
	if fitting := buildsFor(candidates, wanted); len(fitting) > 0 {
		return chooseOnly(fitting)
	}
	vulkanBuilds, fullBuilds := buildsFor(candidates, hardware.GPUBackendVulkan), buildsFor(candidates, hardware.GPUBackendCUDA)
	isMissing := "this release has no build with " + acceleratorName(wanted)
	switch {
	case wanted != hardware.GPUBackendVulkan && len(vulkanBuilds) > 0:
		return chooseOnly(vulkanBuilds).asFallback(isMissing + "; the nocuda build uses the GPU through Vulkan")
	case wanted == hardware.GPUBackendROCm && len(fullBuilds) > 0:
		return chooseOnly(fullBuilds).asFallback(isMissing + "; the full build uses the GPU through Vulkan")
	case wanted == hardware.GPUBackendVulkan && len(fullBuilds) > 0:
		fullBuild := chooseOnly(fullBuilds).asFallback("this release has no nocuda build; the full build also runs without an NVIDIA GPU")
		fullBuild.SuitsNode = fullBuild.Build != nil
		return fullBuild
	default:
		return Recommendation{Reason: isMissing}
	}
}
