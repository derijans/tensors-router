package backendrelease

import "tensors-router/internal/hardware"

func parseLlamaAsset(assetName string) (parsedAsset, bool) {
	reader, isArchive := readArchiveName(assetName)
	if !isArchive {
		return parsedAsset{}, false
	}
	isCompanion := reader.take("cudart") != ""
	if reader.take("llama") == "" || !reader.skipThrough("bin") {
		return parsedAsset{}, false
	}
	build := Build{AssetName: assetName, OS: reader.takeOperatingSystem()}
	distributionVersion := reader.takeVersion()
	build.Accelerator, build.RuntimeVersion = reader.takeAccelerator()
	if build.Accelerator == "" {
		build.Accelerator = acceleratorWhenUnnamed(build.OS)
	}
	flavor := reader.take("adreno", "fp16", "fp32")
	build.Architecture = reader.takeArchitecture()
	build.Variant = joinVariant(distributionVersion, flavor, reader.take("snapdragon"))
	build.ManualOnly = build.Variant != ""
	if !reader.finished() || build.OS == "" || build.Architecture == "" {
		return parsedAsset{}, false
	}
	return parsedAsset{build: build, isCompanion: isCompanion, needsCompanion: build.Accelerator == hardware.GPUBackendCUDA}, true
}
