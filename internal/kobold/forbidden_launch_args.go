package kobold

import (
	"fmt"
	"strings"
)

var forbiddenLaunchFlags = []string{"--host", "--port", "--password", "--beavernetkey", "--hordekey"}

func rejectForbiddenLaunchArgs(args []string) error {
	for _, argument := range args {
		if flag, forbidden := forbiddenLaunchFlagFor(argument); forbidden {
			return fmt.Errorf("extra_args cannot set %s", flag)
		}
	}
	return nil
}

func forbiddenLaunchFlagFor(argument string) (string, bool) {
	name, _, _ := strings.Cut(strings.TrimSpace(argument), "=")
	if !strings.HasPrefix(name, "--") || len(name) <= len("--") {
		return "", false
	}
	for _, flag := range forbiddenLaunchFlags {
		if strings.HasPrefix(flag, name) {
			return flag, true
		}
	}
	return "", false
}
