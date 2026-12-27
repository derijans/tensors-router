package backendwrapper

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWrappersThatWindowsWouldRunThroughCmdAreRefused(t *testing.T) {
	folder := t.TempDir()
	for name, want := range map[string]error{
		"wrapper.exe":      nil,
		"Wrapper.EXE":      nil,
		"wrapper.cmd":      errBatchFile,
		"wrapper.BAT":      errBatchFile,
		"wrapper.bat.":     errBatchFile,
		"wrapper.cmd ":     errBatchFile,
		"wrapper.ps1":      errNotAnExecutable,
		"wrapper.sh":       errNotAnExecutable,
		"wrapper":          errNotAnExecutable,
		"wrapper.exe.bat":  errBatchFile,
		"wrapper.exe.bat ": errBatchFile,
	} {
		if err := checkPathOn("windows", filepath.Join(folder, name)); !errors.Is(err, want) {
			t.Errorf("%q = %v, want %v", name, err, want)
		}
	}
	if err := checkPathOn("linux", filepath.Join(folder, "wrapper.sh")); err != nil {
		t.Errorf("a script on Linux = %v", err)
	}
	if err := checkPathOn("linux", "wrapper.sh"); !errors.Is(err, errNotAbsolute) {
		t.Errorf("a relative path = %v", err)
	}
	if err := CheckFile(""); err != nil {
		t.Errorf("no wrapper = %v", err)
	}
}

func TestAWrapperWithoutTheRightToExecuteIsNamed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no execute permission bit")
	}
	path := filepath.Join(t.TempDir(), "wrapper.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckFile(path); err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "chmod +x") {
		t.Fatalf("got %v", err)
	}
}
