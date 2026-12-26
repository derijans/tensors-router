package native

import "tensors-router/internal/backendendpoint"

const sdcppShortListenFlag = "-l"

func RejectSDCPPReservedArgs(args []string) error {
	return backendendpoint.RejectConflictingArgs(args, "--api-key", "--api-key-file", sdcppShortListenFlag)
}
