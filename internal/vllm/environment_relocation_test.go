//go:build !windows

package vllm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func linkStagedInterpreter(environmentPath string, interpreter string) error {
	link := environmentPythonPath(environmentPath)
	for _, directory := range []string{filepath.Dir(interpreter), filepath.Dir(link)} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			return err
		}
	}
	if err := os.WriteFile(interpreter, []byte("python"), 0o700); err != nil {
		return err
	}
	return os.Symlink(interpreter, link)
}

func TestStagedInterpreterStillResolvesAfterPromotion(t *testing.T) {
	root := t.TempDir()
	stage := filepath.Join(root, "staging", "job", "environment")
	final := filepath.Join(root, "environments", "cuda-1")
	if err := os.MkdirAll(filepath.Dir(final), 0o700); err != nil {
		t.Fatal(err)
	}
	interpreter := filepath.Join(stage, "bootstrap", "python-runtime", "bin", "python3.12")
	if err := linkStagedInterpreter(stage, interpreter); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("python", filepath.Join(stage, "bin", "python3")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "pyvenv.cfg"), []byte("home = "+filepath.Dir(interpreter)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := promoteEnvironment(stage, final); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"python", "python3"} {
		resolved, err := filepath.EvalSymlinks(filepath.Join(final, "bin", name))
		if err != nil || filepath.Base(resolved) != "python3.12" {
			t.Fatalf("%s does not start after promotion: %q %v", name, resolved, err)
		}
	}
	configuration, err := os.ReadFile(filepath.Join(final, "pyvenv.cfg"))
	if err != nil || strings.Contains(string(configuration), "staging") {
		t.Fatalf("pyvenv.cfg still names the staging folder: %q %v", configuration, err)
	}
}

func TestPromotionRefusesAnExistingDestination(t *testing.T) {
	root := t.TempDir()
	stage, final := filepath.Join(root, "stage"), filepath.Join(root, "final")
	for _, path := range []string{stage, final} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := promoteEnvironment(stage, final); err == nil {
		t.Fatal("promotion kept an environment that was not installed by this job")
	}
}
