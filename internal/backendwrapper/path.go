package backendwrapper

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

var (
	errNotAbsolute      = errors.New("must be a full path")
	errBatchFile        = errors.New("must not be a .cmd or .bat file, because cmd.exe would change the arguments; use a program (.exe) that starts the backend")
	errNotAnExecutable  = errors.New("must be a program with the ending .exe, because Windows cannot start a script directly without changing its arguments")
	errNotARegularFile  = errors.New("is not a file")
	batchFileExtensions = []string{".cmd", ".bat"}
)

func CheckPath(path string) error {
	return checkPathOn(runtime.GOOS, path)
}

func checkPathOn(operatingSystem string, path string) error {
	if path == "" {
		return nil
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%w, got %s", errNotAbsolute, path)
	}
	if operatingSystem != "windows" {
		return nil
	}
	extension := strings.ToLower(filepath.Ext(strings.TrimRight(path, ". ")))
	switch {
	case slices.Contains(batchFileExtensions, extension):
		return fmt.Errorf("%w, got %s", errBatchFile, path)
	case !strings.HasSuffix(strings.ToLower(path), ".exe"):
		return fmt.Errorf("%w, got %s", errNotAnExecutable, path)
	default:
		return nil
	}
}

func CheckFile(path string) error {
	if err := CheckPath(path); path == "" || err != nil {
		return err
	}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("names %s, but there is no such file on this node", path)
	case err != nil:
		return fmt.Errorf("cannot be read: %w", err)
	case !info.Mode().IsRegular():
		return fmt.Errorf("names %s, which %w", path, errNotARegularFile)
	}
	if _, err := exec.LookPath(path); err != nil {
		return fmt.Errorf("names %s, which the router is not allowed to execute; make it executable, for example with chmod +x", path)
	}
	return nil
}
