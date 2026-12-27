package kobold

import "os/exec"

func (manager *Manager) launchCommand() *exec.Cmd {
	profile, err := manager.currentLaunchProfile()
	if err != nil {
		panic(err)
	}
	command, _ := manager.launchFor(profile).Command()
	return command
}
