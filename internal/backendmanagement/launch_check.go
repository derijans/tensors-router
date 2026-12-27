package backendmanagement

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"tensors-router/internal/backenddiagnostic"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/native"
	"tensors-router/internal/processcontrol"
)

const (
	testStartLimit   = 30 * time.Second
	outputCloseLimit = 5 * time.Second
	shownOutputLines = 15
)

var (
	errTestStartTimedOut = errors.New("it did not finish in time")

	testStartArguments = map[string]string{
		backendkind.LlamaServer:   "--version",
		backendkind.SDServer:      "--version",
		backendkind.WhisperServer: "--help",
	}
)

func testStart(ctx context.Context, backendID string, binaryPath string) error {
	argument, testable := testStartArguments[backendID]
	if !testable {
		return nil
	}
	return testStartWithin(ctx, testStartLimit, binaryPath, argument)
}

func testStartWithin(parent context.Context, limit time.Duration, binaryPath string, argument string) error {
	ctx, cancel := context.WithTimeoutCause(parent, limit, errTestStartTimedOut)
	defer cancel()
	output := backenddiagnostic.NewCapture()
	output.Begin()
	command := exec.CommandContext(ctx, binaryPath, argument)
	command.Env = native.ProcessEnv(binaryPath, os.Environ())
	command.Stdout, command.Stderr = output, output
	command.Cancel = func() error { return processcontrol.Kill(command) }
	command.WaitDelay = outputCloseLimit
	err := processcontrol.Start(command, processcontrol.Options{HideWindow: true, TerminateWithParent: true})
	if err == nil {
		err = command.Wait()
	}
	if err == nil {
		return nil
	}
	if parent.Err() != nil {
		return context.Cause(parent)
	}
	if ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	shown := lastLines(output.Snapshot().Output, shownOutputLines)
	return &TestStartError{Argument: argument, Cause: err, Hint: startFailureHint(err, shown), Output: shown}
}

func lastLines(output string, count int) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return strings.Join(lines[max(0, len(lines)-count):], "\n")
}
