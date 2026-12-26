package proxy

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"tensors-router/internal/backendlaunch"
)

const (
	brokenInstallation    = "broken"
	installationHoldsLoad = "hold-start"
	installationHoldsWork = "hold-requests"
	installationAnswering = "answering"

	backendEventTimeout = 30 * time.Second
)

var (
	fakeBackendDirectory  string
	fakeBackendExecutable = sync.OnceValues(buildFakeBackend)
)

func TestMain(m *testing.M) {
	code := m.Run()
	if fakeBackendDirectory != "" {
		_ = os.RemoveAll(fakeBackendDirectory)
	}
	os.Exit(code)
}

func buildFakeBackend() (string, error) {
	directory, err := os.MkdirTemp("", "tensors-router-fake-backend-")
	if err != nil {
		return "", err
	}
	fakeBackendDirectory = directory
	executable := filepath.Join(directory, "fake-backend")
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	if output, err := exec.Command("go", "build", "-o", executable, "./testdata/fakebackend").CombinedOutput(); err != nil {
		return "", fmt.Errorf("fake backend build failed: %w: %s", err, output)
	}
	return executable, nil
}

type fakeInstallations struct {
	t          *testing.T
	root       string
	executable string
}

func newFakeInstallations(t *testing.T) *fakeInstallations {
	t.Helper()
	executable, err := fakeBackendExecutable()
	if err != nil {
		t.Fatal(err)
	}
	return &fakeInstallations{t: t, root: t.TempDir(), executable: executable}
}

func (installations *fakeInstallations) install(version string, markers ...string) backendlaunch.Installation {
	installations.t.Helper()
	directory := filepath.Join(installations.root, version)
	if err := os.Mkdir(directory, 0o700); err != nil {
		installations.t.Fatal(err)
	}
	content, err := os.ReadFile(installations.executable)
	if err != nil {
		installations.t.Fatal(err)
	}
	binaryPath := filepath.Join(directory, filepath.Base(installations.executable))
	if err := os.WriteFile(binaryPath, content, 0o700); err != nil {
		installations.t.Fatal(err)
	}
	for _, marker := range markers {
		installations.mark(version, marker)
	}
	return backendlaunch.Installation{ID: version, BinaryPath: binaryPath}
}

func (installations *fakeInstallations) mark(version string, marker string) {
	installations.t.Helper()
	if err := os.WriteFile(filepath.Join(installations.root, version, marker), nil, 0o600); err != nil {
		installations.t.Fatal(err)
	}
}

func (installations *fakeInstallations) unmark(version string, marker string) {
	installations.t.Helper()
	if err := os.Remove(filepath.Join(installations.root, version, marker)); err != nil {
		installations.t.Fatal(err)
	}
}

func (installations *fakeInstallations) awaitAnswering(version string) {
	installations.t.Helper()
	awaitCondition(installations.t, version+" receives a request", func() bool {
		_, err := os.Stat(filepath.Join(installations.root, version, installationAnswering))
		return err == nil
	})
}

func (installations *fakeInstallations) launches() []string {
	content, err := os.ReadFile(filepath.Join(installations.root, "launches.log"))
	if err != nil {
		return nil
	}
	return strings.Fields(string(content))
}

func awaitCondition(t *testing.T, description string, reached func() bool) {
	t.Helper()
	deadline := time.Now().Add(backendEventTimeout)
	for !reached() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", description)
		}
		time.Sleep(2 * time.Millisecond)
	}
}
