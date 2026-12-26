package backendmanagement

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

var (
	fakeServerDirectory string
	fakeServer          = sync.OnceValues(buildFakeServer)
)

func buildFakeServer() ([]byte, error) {
	directory, err := os.MkdirTemp("", "tensors-router-fake-server-")
	if err != nil {
		return nil, err
	}
	fakeServerDirectory = directory
	program := filepath.Join(directory, "server.exe")
	if output, err := exec.Command("go", "build", "-ldflags", "-s -w", "-o", program, "./testdata/fakeserver").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("build the fake server: %w: %s", err, output)
	}
	return os.ReadFile(program)
}

func fakeServerProgram(t *testing.T) []byte {
	t.Helper()
	program, err := fakeServer()
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func writeProgram(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o700); err != nil {
		t.Fatal(err)
	}
}
