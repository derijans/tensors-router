package vllm

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRuntimesKeepTemporaryFilesInTheDataDirectory(t *testing.T) {
	harness := newPackageManagerHarness(t)
	directory := filepath.Join(harness.options.DataDir, "tmp")
	leftover := filepath.Join(directory, "leftover.so")
	if err := os.WriteFile(leftover, nil, 0o600); err != nil {
		t.Fatalf("the temporary directory is missing after the start: %v", err)
	}

	if environment := harness.manager.withRuntimeTemporaryDirectory(installMethodPackages, []string{"HOME=/h"}); !slices.Contains(environment, "HOME=/h") || !slices.Contains(environment, "TMPDIR="+directory) {
		t.Errorf("environment of a package runtime = %v", environment)
	}
	if environment := harness.manager.withRuntimeTemporaryDirectory("oci", nil); len(environment) != 0 {
		t.Errorf("a path of the host reached the container engine: %v", environment)
	}

	harness.start(t)
	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Errorf("temporary files survived a restart: %v", err)
	}
}
