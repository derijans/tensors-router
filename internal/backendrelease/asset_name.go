package backendrelease

import (
	"regexp"
	"slices"
	"strings"

	"tensors-router/internal/hardware"
)

const (
	acceleratorSYCL     = "sycl"
	acceleratorOpenVINO = "openvino"
	acceleratorOpenCL   = "opencl"
	acceleratorZDNN     = "zdnn"
)

var (
	versionPart           = regexp.MustCompile(`^\d+(\.\d+)*$`)
	cudaPartWithVersion   = regexp.MustCompile(`^cu(?:da)?(\d+)$`)
	releaseArchiveEndings = []string{".zip", ".tar.gz", ".tgz"}
	operatingSystemParts  = map[string]string{
		"win": "windows", "windows": "windows",
		"linux": "linux", "ubuntu": "linux",
		"darwin": "darwin", "macos": "darwin", "mac": "darwin", "osx": "darwin",
		"android": "android",
	}
	architectureParts = map[string]string{
		"x64": "amd64", "x86_64": "amd64", "amd64": "amd64",
		"arm64": "arm64", "aarch64": "arm64",
		"x86": "386", "win32": "386",
		"s390x": "s390x",
	}
	acceleratorParts = map[string]string{
		"cpu":  hardware.GPUBackendCPU,
		"cuda": hardware.GPUBackendCUDA, "cublas": hardware.GPUBackendCUDA,
		"rocm": hardware.GPUBackendROCm, "hip": hardware.GPUBackendROCm,
		"vulkan":   hardware.GPUBackendVulkan,
		"metal":    hardware.GPUBackendMetal,
		"sycl":     acceleratorSYCL,
		"openvino": acceleratorOpenVINO,
		"opencl":   acceleratorOpenCL,
		"zdnn":     acceleratorZDNN,
	}
)

type assetNameReader struct {
	parts []string
}

func readNameParts(name string) *assetNameReader {
	return &assetNameReader{parts: strings.Split(strings.ToLower(name), "-")}
}

func readArchiveName(assetName string) (*assetNameReader, bool) {
	lowerName := strings.ToLower(assetName)
	for _, ending := range releaseArchiveEndings {
		if stem, isArchive := strings.CutSuffix(lowerName, ending); isArchive {
			return readNameParts(stem), true
		}
	}
	return nil, false
}

func (reader *assetNameReader) next() string {
	if len(reader.parts) == 0 {
		return ""
	}
	return reader.parts[0]
}

func (reader *assetNameReader) advance() {
	reader.parts = reader.parts[1:]
}

func (reader *assetNameReader) finished() bool {
	return len(reader.parts) == 0
}

func (reader *assetNameReader) take(words ...string) string {
	word := reader.next()
	if word == "" || !slices.Contains(words, word) {
		return ""
	}
	reader.advance()
	return word
}

func (reader *assetNameReader) skipThrough(word string) bool {
	index := slices.Index(reader.parts, word)
	if index < 0 {
		return false
	}
	reader.parts = reader.parts[index+1:]
	return true
}

func (reader *assetNameReader) takeVersion() string {
	version := reader.next()
	if !versionPart.MatchString(version) {
		return ""
	}
	reader.advance()
	return version
}

func (reader *assetNameReader) takeOperatingSystem() string {
	operatingSystem := operatingSystemParts[reader.next()]
	for operatingSystem != "" && operatingSystemParts[reader.next()] == operatingSystem {
		reader.advance()
	}
	return operatingSystem
}

func (reader *assetNameReader) takeArchitecture() string {
	architecture := architectureParts[reader.next()]
	if architecture != "" {
		reader.advance()
	}
	return architecture
}

func (reader *assetNameReader) takeAccelerator() (string, string) {
	if joined := cudaPartWithVersion.FindStringSubmatch(reader.next()); joined != nil {
		reader.advance()
		return hardware.GPUBackendCUDA, joined[1]
	}
	accelerator := acceleratorParts[reader.next()]
	if accelerator == "" {
		return "", ""
	}
	reader.advance()
	return accelerator, reader.takeVersion()
}

func acceleratorWhenUnnamed(operatingSystem string) string {
	if operatingSystem == "darwin" {
		return hardware.GPUBackendMetal
	}
	return hardware.GPUBackendCPU
}

func joinVariant(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), "-")
}
