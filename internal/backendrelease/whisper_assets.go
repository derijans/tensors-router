package backendrelease

func parseWhisperAsset(assetName string) (parsedAsset, bool) {
	reader, isArchive := readArchiveName(assetName)
	if !isArchive || reader.take("whisper") == "" {
		return parsedAsset{}, false
	}
	mathLibrary := reader.take("blas")
	accelerator, runtimeVersion := reader.takeAccelerator()
	if reader.take("bin") == "" {
		return parsedAsset{}, false
	}
	build := Build{AssetName: assetName, OS: reader.takeOperatingSystem()}
	if build.OS == "" {
		build.OS = "windows"
	}
	if accelerator == "" {
		accelerator, runtimeVersion = reader.takeAccelerator()
	}
	if accelerator == "" {
		accelerator = acceleratorWhenUnnamed(build.OS)
	}
	build.Accelerator, build.RuntimeVersion = accelerator, runtimeVersion
	build.Variant = joinVariant(mathLibrary, reader.take("adreno"))
	build.ManualOnly = build.Variant != ""
	build.Architecture = reader.takeArchitecture()
	if !reader.finished() || build.Architecture == "" {
		return parsedAsset{}, false
	}
	return parsedAsset{build: build}, true
}
