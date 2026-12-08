package native

import "tensors-router/internal/catalog"

func appendSDCPPMemoryArguments(args *[]string, metadata catalog.RuntimeConfig) {
	appendStringArg(args, "--max-vram", nativeSingleString(metadata.SDMaxVRAM))
	appendStringArg(args, "--max-ram", nativeSingleString(metadata.SDMaxRAM))
	appendOptionalIntArg(args, "--weight-residency-ttl", metadata.SDWeightResidencyTTL)
	appendFlag(args, "--eager-load", metadata.SDEagerLoad != nil && *metadata.SDEagerLoad)
}
