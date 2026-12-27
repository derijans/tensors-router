package backendrelease

import (
	"fmt"
	"slices"

	"tensors-router/internal/hardware"
)

type acceleratorFit struct {
	builds      []Build
	reason      string
	needsChoice bool
}

func fitAccelerator(candidates []Build, node Node) acceleratorFit {
	wanted := node.wantedAccelerator()
	builds := buildsFor(candidates, wanted)
	if len(builds) == 0 {
		return acceleratorFit{reason: fmt.Sprintf("this release has no %s build for %s", acceleratorName(wanted), node.platform())}
	}
	switch wanted {
	case hardware.GPUBackendCUDA:
		return fitCUDA(builds, node.CUDAVersion)
	case hardware.GPUBackendROCm:
		return fitROCm(builds, node.ROCmVersion)
	default:
		return acceleratorFit{builds: builds}
	}
}

func fitCUDA(builds []Build, driverVersion string) acceleratorFit {
	complete := slices.DeleteFunc(slices.Clone(builds), func(build Build) bool { return build.CompanionMissing })
	if len(complete) == 0 {
		return acceleratorFit{reason: "the archive with the CUDA libraries is missing from this release, so its CUDA build needs extra steps"}
	}
	driver, known := parseRuntimeVersion(driverVersion)
	if !known {
		return acceleratorFit{needsChoice: true, reason: "the CUDA version of the NVIDIA driver was not detected; choose a build"}
	}
	runnable := buildsWithVersion(complete, func(version runtimeVersion) bool { return version.runsOnDriver(driver) })
	if len(runnable) == 0 {
		return acceleratorFit{reason: fmt.Sprintf("the NVIDIA driver supports CUDA %s, which is older than every CUDA build", driverVersion)}
	}
	return acceleratorFit{builds: newestVersionOf(runnable)}
}

func fitROCm(builds []Build, installedVersion string) acceleratorFit {
	installed, known := parseRuntimeVersion(installedVersion)
	if !known {
		return acceleratorFit{needsChoice: true, reason: "the installed ROCm version was not detected; choose a build"}
	}
	sameMajor := buildsWithVersion(builds, func(version runtimeVersion) bool { return version.major == installed.major })
	if len(sameMajor) == 0 {
		return acceleratorFit{reason: fmt.Sprintf("no ROCm build matches the installed ROCm %d", installed.major)}
	}
	notNewer := buildsWithVersion(sameMajor, func(version runtimeVersion) bool { return version.runsOnDriver(installed) })
	if len(notNewer) > 0 {
		return acceleratorFit{builds: newestVersionOf(notNewer)}
	}
	return acceleratorFit{builds: oldestVersionOf(sameMajor)}
}

func buildsFor(candidates []Build, accelerator string) []Build {
	return slices.DeleteFunc(slices.Clone(candidates), func(build Build) bool { return build.Accelerator != accelerator })
}

func acceleratorName(accelerator string) string {
	switch accelerator {
	case hardware.GPUBackendCUDA:
		return "CUDA"
	case hardware.GPUBackendROCm:
		return "ROCm"
	case hardware.GPUBackendVulkan:
		return "Vulkan"
	case hardware.GPUBackendMetal:
		return "Metal"
	case hardware.GPUBackendCPU:
		return "CPU"
	default:
		return accelerator
	}
}
