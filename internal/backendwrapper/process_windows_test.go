package backendwrapper

import "golang.org/x/sys/windows"

const stillActive = 259

func processIsRunning(pid int) bool {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(process) }()
	var exitCode uint32
	return windows.GetExitCodeProcess(process, &exitCode) == nil && exitCode == stillActive
}
