package vllm

const (
	PackageProfileCPU  = "cpu"
	PackageProfileCUDA = "cuda"
	PackageProfileROCm = "rocm"

	SupportedVLLMVersion = "0.36.0"

	defaultPackagePython = "3.12"
	rocmPackagePython    = "3.14"
	rocmPackageVersion   = SupportedVLLMVersion + "+rocm101"
	rocmPackageIndexURL  = "https://wheels.vllm.ai/rocm/" + SupportedVLLMVersion + "/rocm101"
	cpuPackageVersion    = SupportedVLLMVersion + "+cpu"
	cpuTorchBackend      = "cpu"

	cpuWheelURLPrefix = "https://github.com/vllm-project/vllm/releases/download/v" + SupportedVLLMVersion + "/vllm-" + SupportedVLLMVersion + "%2Bcpu-cp311-abi3-manylinux_2_39_"
)

var cpuWheelURLByArchitecture = map[string]string{
	"amd64": cpuWheelURLPrefix + "x86_64.whl",
	"arm64": cpuWheelURLPrefix + "aarch64.whl",
}

type packageFootprint struct {
	DownloadBytes  int64
	InstalledBytes int64
}

var packageFootprintByProfile = map[string]packageFootprint{
	PackageProfileCPU:  {DownloadBytes: 1_300_000_000, InstalledBytes: 3_300_000_000},
	PackageProfileCUDA: {DownloadBytes: 4_200_000_000, InstalledBytes: 9_300_000_000},
	PackageProfileROCm: {DownloadBytes: 16_500_000_000, InstalledBytes: 23_400_000_000},
}

var minimumGlibcByProfile = map[string]glibcVersion{
	PackageProfileCPU:  {Major: 2, Minor: 39},
	PackageProfileCUDA: {Major: 2, Minor: 28},
	PackageProfileROCm: {Major: 2, Minor: 35},
}
