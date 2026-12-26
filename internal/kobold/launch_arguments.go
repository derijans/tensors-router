package kobold

import "strings"

func (manager *Manager) LaunchArguments() []string {
	profile, err := manager.currentLaunchProfile()
	if err != nil {
		return nil
	}
	return manager.launchArgumentsFor(profile)
}

func (manager *Manager) launchArgumentsFor(profile LaunchProfile) []string {
	host, port := manager.endpoint.HostPort()
	args := []string{
		"--host", host,
		"--port", port,
		"--admin",
		"--adminpassword", manager.adminPassword,
		"--admindir", manager.config.ConfigDir,
	}
	args = append(args, manager.queueLimitArguments(profile)...)
	if profile.NoModel || manager.forceNoModel || manager.role == embeddingsRole {
		args = append(args, "--nomodel")
	}
	if profile.SkipLauncher {
		args = append(args, "--skiplauncher")
	}
	if profile.Quiet {
		args = append(args, "--quiet")
	}
	manager.state.Lock()
	roleArgs := append([]string(nil), manager.roleArgs...)
	manager.state.Unlock()
	extraArgs := launchExtraArgs(profile.ExtraArgs)
	if manager.role == embeddingsRole {
		extraArgs = embeddingLaunchExtraArgs(extraArgs, len(roleArgs) > 0)
	}
	args = append(args, extraArgs...)
	args = append(args, roleArgs...)
	return args
}
func launchExtraArgs(args []string) []string {
	filtered := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "--routermode" {
			continue
		}
		filtered = append(filtered, arg)
	}
	return filtered
}

func embeddingLaunchExtraArgs(args []string, cpu bool) []string {
	owned := map[string]bool{"--usecpu": true}
	if cpu {
		owned["--usecuda"] = true
		owned["--usecublas"] = true
		owned["--usevulkan"] = true
		owned["--gpulayers"] = true
		owned["--tensor_split"] = true
		owned["--maingpu"] = true
	}
	filtered := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		argument := args[index]
		key := argument
		if separator := strings.IndexByte(key, '='); separator >= 0 {
			key = key[:separator]
		}
		if !owned[key] {
			filtered = append(filtered, argument)
			continue
		}
		if argument == key && index+1 < len(args) && !strings.HasPrefix(args[index+1], "--") {
			index++
		}
	}
	return filtered
}
