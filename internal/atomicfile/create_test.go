package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestCreateNeverReplacesAFileAndLeavesNothingElse(t *testing.T) {
	for name, create := range map[string]func(string, []byte, os.FileMode) error{"with link": Create, "without link": createWithoutLink} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			path := filepath.Join(folder, "model.kcpps")
			if err := create(path, []byte("first"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := create(path, []byte("second"), 0o600); !errors.Is(err, fs.ErrExist) {
				t.Fatalf("error = %v, want that the file exists", err)
			}
			if content, err := os.ReadFile(path); err != nil || string(content) != "first" {
				t.Fatalf("content = %q, error %v", content, err)
			}
			if entries, err := os.ReadDir(folder); err != nil || len(entries) != 1 {
				t.Fatalf("files = %v, error %v", entries, err)
			}
		})
	}
}
