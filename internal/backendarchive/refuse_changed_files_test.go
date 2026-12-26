package backendarchive

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tensors-router/internal/backendarchive/archivetest"
)

func TestACompanionMayRepeatFilesButNotChangeThem(t *testing.T) {
	for name, test := range map[string]struct {
		entry archivetest.Entry
		want  error
	}{
		"same file":           {archivetest.Entry{Name: "lib/shared.dll", Content: "main"}, nil},
		"new file":            {archivetest.Entry{Name: "lib/cuda.dll", Content: "cuda"}, nil},
		"same size, changed":  {archivetest.Entry{Name: "lib/shared.dll", Content: "evil"}, ErrChangedFile},
		"other size, changed": {archivetest.Entry{Name: "lib/shared.dll", Content: "main and more"}, ErrChangedFile},
	} {
		t.Run(name, func(t *testing.T) {
			directory := t.TempDir()
			archivePath := filepath.Join(directory, "companion.zip")
			installed := filepath.Join(directory, "installed")
			shared := filepath.Join(installed, "lib", "shared.dll")
			if err := errors.Join(os.MkdirAll(filepath.Dir(shared), 0o700), os.WriteFile(shared, []byte("main"), 0o600), os.WriteFile(archivePath, archivetest.Zip(t, test.entry), 0o600)); err != nil {
				t.Fatal(err)
			}
			archive, err := Inspect(t.Context(), archivePath, FormatZip, DefaultLimits())
			if err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(installed)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			if err := archive.Extract(t.Context(), Extraction{Destination: root, RefuseChangedFiles: true}); !errors.Is(err, test.want) {
				t.Fatalf("got %v, want %v", err, test.want)
			}
			if content, err := os.ReadFile(shared); err != nil || string(content) != "main" {
				t.Fatalf("the installed file is now %q (%v)", content, err)
			}
		})
	}
}
