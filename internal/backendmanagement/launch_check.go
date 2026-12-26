package backendmanagement

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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
	testStartLimit     = 30 * time.Second
	outputCloseLimit   = 5 * time.Second
	shownOutputLines   = 15
	missingLibraryHint = "a library the program needs is missing or does not fit; install the program together with its libraries as one archive"
	missingLoaderHint  = "this system cannot start programs of this kind, for example a glibc program on Alpine Linux; use a build made for this system"
)

var (
	errTestStartTimedOut = errors.New("it did not finish in time")

	testStartArguments = map[string]string{
		backendkind.LlamaServer:   "--version",
		backendkind.SDServer:      "--version",
		backendkind.WhisperServer: "--help",
	}
)

type TestStartError struct {
	Argument string
	Cause    error
	Hint     string
	Output   string
}

func (err *TestStartError) Error() string {
	message := fmt.Sprintf("the test start of the program with %s failed: %v", err.Argument, err.Cause)
	if err.Hint != "" {
		message += "; " + err.Hint
	}
	if err.Output != "" {
		message += "\n" + err.Output
	}
	return message
}

func (err *TestStartError) Unwrap() error { return err.Cause }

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

const (
	windowsLibraryNotFound    = 0xC0000135
	windowsEntryPointNotFound = 0xC0000139
	windowsInvalidImage       = 0xC000007B
)

func startFailureHint(err error, output string) string {
	switch {
	case lacksLibrary(err, output):
		return missingLibraryHint
	case errors.Is(err, fs.ErrNotExist):
		return missingLoaderHint
	default:
		return ""
	}
}

func lacksLibrary(err error, output string) bool {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		switch uint32(exit.ExitCode()) {
		case windowsLibraryNotFound, windowsEntryPointNotFound, windowsInvalidImage:
			return true
		}
	}
	return strings.Contains(output, "error while loading shared libraries") ||
		strings.Contains(output, "Library not loaded") ||
		strings.Contains(output, "symbol lookup error")
}
