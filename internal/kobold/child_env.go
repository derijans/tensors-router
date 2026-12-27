package kobold

import (
	"os"
	"strings"

	"tensors-router/internal/backendwrapper"
)

const koboldPasswordVariable = "KCPP_PASSWORD"

func (manager *Manager) launchFor(profile LaunchProfile) backendwrapper.Launch {
	return backendwrapper.Launch{
		WrapperPath: profile.WrapperPath,
		Program:     profile.BinaryPath,
		Arguments:   manager.launchArgumentsFor(profile),
		Environment: koboldProcessEnv(os.Environ()),
	}
}

func koboldProcessEnv(parent []string) []string {
	env := make([]string, 0, len(parent))
	for _, entry := range parent {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, koboldPasswordVariable) {
			continue
		}
		env = append(env, entry)
	}
	return env
}
