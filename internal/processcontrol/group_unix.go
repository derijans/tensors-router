//go:build unix

package processcontrol

import (
	"os/exec"
	"syscall"
)

func StartGroup(cmd *exec.Cmd, options Options) (endLeftovers func(), err error) {
	if err := Start(cmd, options); err != nil {
		return nil, err
	}
	group := cmd.Process.Pid
	return func() { _ = syscall.Kill(-group, syscall.SIGKILL) }, nil
}
