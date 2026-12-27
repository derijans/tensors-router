package backendrelease

import (
	"fmt"
	"regexp"
	"strings"

	"tensors-router/internal/hardware"
)

const (
	cudaToolkitArchive = "https://developer.nvidia.com/cuda-toolkit-archive"
	rocmDocumentation  = "https://rocm.docs.amd.com"
	routerRestartHint  = "Then restart the router, so that it finds the new libraries."
)

var gpuLibrary = regexp.MustCompile(`(?i)^(lib)?(cu(da|blas|fft|dnn|sparse|solver)|nv|amdhip|hip|roc|hsa|amd_comgr)`)

type MissingRuntime struct {
	Summary string
	Steps   []string
}

func (build Build) missingRuntime() *MissingRuntime {
	if !build.CompanionMissing {
		return nil
	}
	return &MissingRuntime{
		Summary: fmt.Sprintf("This build uses %s of NVIDIA. The project publishes these files in a second archive, but this release does not have it.", build.cudaLibraries()),
		Steps: append([]string{
			"Check again later, or choose an older release that has both archives. The second archive is sometimes uploaded a little later.",
		}, build.runtimeSteps()...),
	}
}

func StepsForMissingLibrary(backendID string, installedFiles []string, library string) []string {
	parse, known := assetParserFor(backendID)
	if !known || len(installedFiles) == 0 {
		return nil
	}
	asset, understood := parse(installedFiles[0])
	lacksCompanion := asset.needsCompanion && len(installedFiles) == 1
	if !understood || library == "" && !lacksCompanion || library != "" && !gpuLibrary.MatchString(library) {
		return nil
	}
	return asset.build.runtimeSteps()
}

func (build Build) runtimeSteps() []string {
	switch build.Accelerator {
	case hardware.GPUBackendCUDA:
		return []string{
			fmt.Sprintf("Install the CUDA Toolkit %s, or a later version %d.x, on this node: %s. %s %s", build.RuntimeVersion, build.runtimeMajor(), cudaToolkitArchive, build.librarySearchHint(), routerRestartHint),
			fmt.Sprintf("Or put %s next to the program, pack everything into one archive, and use Upload.", build.cudaLibraries()),
		}
	case hardware.GPUBackendROCm:
		return []string{
			fmt.Sprintf("Install AMD ROCm %s on this node: %s. %s %s", build.RuntimeVersion, rocmDocumentation, build.librarySearchHint(), routerRestartHint),
		}
	default:
		return nil
	}
}

func (build Build) runtimeMajor() int {
	version, _ := parseRuntimeVersion(build.RuntimeVersion)
	return version.major
}

func (build Build) cudaLibraries() string {
	major := build.runtimeMajor()
	names := []string{fmt.Sprintf("libcudart.so.%d", major), fmt.Sprintf("libcublas.so.%d", major), fmt.Sprintf("libcublasLt.so.%d", major)}
	if build.OS == "windows" {
		names = []string{fmt.Sprintf("cudart64_%d.dll", major), fmt.Sprintf("cublas64_%d.dll", major), fmt.Sprintf("cublasLt64_%d.dll", major)}
	}
	return strings.Join(names[:2], ", ") + " and " + names[2]
}

func (build Build) librarySearchHint() string {
	if build.OS == "windows" {
		return "Its folder with the DLL files must be in the system PATH."
	}
	return "Its library folder must be known to the system (ldconfig), or be in LD_LIBRARY_PATH of the router."
}
