package kobold

import (
	"os"
	"os/exec"
	"strings"
)

const koboldPasswordVariable = "KCPP_PASSWORD"

func (manager *Manager) launchCommandFor(profile LaunchProfile) *exec.Cmd {
	command := exec.Command(profile.BinaryPath, manager.launchArgumentsFor(profile)...)
	command.Env = koboldProcessEnv(os.Environ())
	return command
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
