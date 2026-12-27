package backendwrapper

import (
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"tensors-router/internal/processcontrol"
)

const (
	ProgramVariable = "TENSORS_ROUTER_BACKEND_PROGRAM"

	outputCloseLimit = 5 * time.Second
)

type Launch struct {
	WrapperPath string
	Program     string
	Arguments   []string
	Environment []string
}

func (launch Launch) Command() (*exec.Cmd, error) {
	if launch.WrapperPath == "" {
		command := exec.Command(launch.Program, launch.Arguments...)
		command.Env = launch.Environment
		return command, nil
	}
	if err := CheckFile(launch.WrapperPath); err != nil {
		return nil, fmt.Errorf("the wrapper cannot be started: wrapper_path %w", err)
	}
	program, err := fullPath(launch.Program)
	if err != nil {
		return nil, fmt.Errorf("find the backend program for the wrapper %s: %w", launch.WrapperPath, err)
	}
	command := exec.Command(launch.WrapperPath, launch.Arguments...)
	command.Env = append(launch.Environment[:len(launch.Environment):len(launch.Environment)], ProgramVariable+"="+program)
	command.WaitDelay = outputCloseLimit
	return command, nil
}

func fullPath(program string) (string, error) {
	found, err := exec.LookPath(program)
	if err != nil && !errors.Is(err, exec.ErrDot) {
		return "", err
	}
	return filepath.Abs(found)
}

func (launch Launch) Start(command *exec.Cmd, options processcontrol.Options) (endLeftovers func(), err error) {
	if launch.WrapperPath == "" {
		return func() {}, processcontrol.Start(command, options)
	}
	endLeftovers, err = processcontrol.StartGroup(command, options)
	switch {
	case err == nil:
		return endLeftovers, nil
	case errors.Is(err, syscall.ENOEXEC):
		return nil, fmt.Errorf("the wrapper %s cannot be started: %w; a script needs a first line such as #!/bin/bash", launch.WrapperPath, err)
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("the wrapper %s cannot be started: %w; the interpreter in its first line does not exist on this node, or the file has Windows line endings", launch.WrapperPath, err)
	default:
		return nil, fmt.Errorf("the wrapper %s cannot be started: %w", launch.WrapperPath, err)
	}
}

func (launch Launch) Explain(failure error) error {
	if failure == nil || launch.WrapperPath == "" {
		return failure
	}
	return fmt.Errorf("%w (started through the wrapper %s)", failure, launch.WrapperPath)
}
