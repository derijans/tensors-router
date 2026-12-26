package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirectoriesAreComparedByPathOnADriveWithoutFileIDs(t *testing.T) {
	everyFileLooksTheSame := fileComparison(func(os.FileInfo, os.FileInfo) bool { return true })
	directory := t.TempDir()
	configDir := filepath.Join(directory, "kcpps")
	for _, folder := range []string{configDir, filepath.Join(directory, "managed"), filepath.Join(configDir, "managed")} {
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for candidate, want := range map[string]bool{
		filepath.Join(directory, "managed"):            false,
		filepath.Join(directory, "missing", "managed"): false,
		configDir:                           true,
		filepath.Join(configDir, "managed"): true,
	} {
		inside, err := directoryContainsBy(everyFileLooksTheSame, configDir, candidate)
		if err != nil || inside != want {
			t.Errorf("%s inside %s = %t, %v, want %t", candidate, configDir, inside, err, want)
		}
	}
}
