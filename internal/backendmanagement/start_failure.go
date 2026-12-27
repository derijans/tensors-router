package backendmanagement

import (
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"regexp"
	"strings"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendrelease"
)

const (
	missingLibraryHint = "a library the program needs is missing or does not fit; install the program together with its libraries as one archive"
	missingLoaderHint  = "this system cannot start programs of this kind, for example a glibc program on Alpine Linux; use a build made for this system"

	windowsLibraryNotFound    = 0xC0000135
	windowsEntryPointNotFound = 0xC0000139
	windowsInvalidImage       = 0xC000007B
)

var missingLibraryName = regexp.MustCompile(`error while loading shared libraries: ([^:\s]+):`)

type TestStartError struct {
	Argument string
	Cause    error
	Hint     string
	Steps    []string
	Output   string
}

func (err *TestStartError) Error() string {
	message := fmt.Sprintf("the test start of the program with %s failed: %v", err.Argument, err.Cause)
	if err.Hint != "" {
		message += "; " + err.Hint
	}
	for number, step := range err.Steps {
		message += fmt.Sprintf("\n%d. %s", number+1, step)
	}
	if err.Output != "" {
		message += "\n" + err.Output
	}
	return message
}

func (err *TestStartError) Unwrap() error { return err.Cause }

func withRuntimeSteps(err error, installation backendinventory.Installation) error {
	var failed *TestStartError
	if !errors.As(err, &failed) || !lacksLibrary(failed.Cause, failed.Output) {
		return err
	}
	files := make([]string, len(installation.Payloads))
	for index, payload := range installation.Payloads {
		files[index] = payload.Name
	}
	failed.Steps = backendrelease.StepsForMissingLibrary(installation.BackendID, files, libraryNamedIn(failed.Output))
	return err
}

func libraryNamedIn(output string) string {
	if named := missingLibraryName.FindStringSubmatch(output); named != nil {
		return named[1]
	}
	return ""
}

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
