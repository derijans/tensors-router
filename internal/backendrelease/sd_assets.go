package backendrelease

import "tensors-router/internal/hardware"

func parseSDAsset(assetName string) (parsedAsset, bool) {
	reader, isArchive := readArchiveName(assetName)
	if !isArchive {
		return parsedAsset{}, false
	}
	isCompanion := reader.take("cudart") != ""
	if reader.take("sd") == "" || !reader.skipThrough("bin") {
		return parsedAsset{}, false
	}
	build := Build{AssetName: assetName, OS: reader.takeOperatingSystem()}
	build.Variant = reader.takeVersion()
	architectureBeforeAccelerator := reader.takeArchitecture()
	build.Accelerator, build.RuntimeVersion = reader.takeAccelerator()
	if build.Accelerator == "" {
		build.Accelerator = acceleratorWhenUnnamed(build.OS)
	}
	build.Architecture = architectureBeforeAccelerator
	if build.Architecture == "" {
		build.Architecture = reader.takeArchitecture()
	}
	if !reader.finished() || build.OS == "" || build.Architecture == "" {
		return parsedAsset{}, false
	}
	return parsedAsset{build: build, isCompanion: isCompanion, needsCompanion: build.Accelerator == hardware.GPUBackendCUDA && build.OS == "windows"}, true
}
