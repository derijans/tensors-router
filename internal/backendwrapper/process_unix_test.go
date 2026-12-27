//go:build unix

package backendwrapper

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"tensors-router/internal/processcontrol"
)

func processIsRunning(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	status, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return !os.IsNotExist(err)
	}
	_, state, _ := strings.Cut(string(status), ") ")
	return !strings.HasPrefix(state, "Z")
}

func TestAScriptThatCannotStartExplainsWhy(t *testing.T) {
	for name, test := range map[string]struct {
		content string
		hint    string
	}{
		"no first line":        {"exec true\n", "#!/bin/bash"},
		"windows line endings": {"#!/bin/sh\r\nexec true\r\n", "Windows line endings"},
	} {
		path := filepath.Join(t.TempDir(), "wrapper.sh")
		if err := os.WriteFile(path, []byte(test.content), 0o700); err != nil {
			t.Fatal(err)
		}
		launch := Launch{WrapperPath: path, Program: "/bin/true"}
		command, err := launch.Command()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := launch.Start(command, processcontrol.Options{}); err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), test.hint) {
			t.Errorf("%s = %v", name, err)
		}
	}
}
