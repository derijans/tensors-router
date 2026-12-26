package backendinventory

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func createFolders(t *testing.T, directory Directory) *Folders {
	t.Helper()
	folders, err := directory.Create()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(folders.Close)
	return folders
}

func putInPlace(t *testing.T, directory Directory, id string, files map[string]string) Installation {
	t.Helper()
	folders, err := directory.Create()
	if err != nil {
		t.Fatal(err)
	}
	defer folders.Close()
	staging, err := folders.Stage("operation-" + id)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := staging.OpenTree()
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := tree.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := tree.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	digest, err := DigestTree(t.Context(), tree)
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.Close(); err != nil {
		t.Fatal(err)
	}
	installation := Installation{ID: id, BackendID: "llama-server", Provenance: Provenance{Version: "b1", Origin: OriginUploaded, Trust: TrustUploaded}, TreeSHA256: digest.SHA256, Executable: "server", FileState: FilesReady}
	installation.Folder = InstallationFolder(installation.BackendID, installation.Provenance, id)
	if err := staging.MoveInto(t.Context(), installation.Folder); err != nil {
		t.Fatal(err)
	}
	if err := staging.Discard(); err != nil {
		t.Fatal(err)
	}
	return installation
}

func expectFileState(t *testing.T, directory Directory, installation Installation, want FileState) {
	t.Helper()
	state, err := directory.CheckFiles(t.Context(), installation)
	if err != nil || state != want {
		t.Fatalf("file state = %q (%v), want %q", state, err, want)
	}
}

func linkDirectory(t *testing.T, target string, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("create a junction: %v: %s", err, output)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestAnyChangeInAManagedFolderIsNoticed(t *testing.T) {
	files := map[string]string{"server": "program", "lib/one.dll": "first", "lib/two.dll": "second"}
	changes := map[string]func(folder string) error{
		"one byte": func(folder string) error {
			return os.WriteFile(filepath.Join(folder, "server"), []byte("prograM"), 0o600)
		},
		"added library": func(folder string) error { return os.WriteFile(filepath.Join(folder, "version.dll"), nil, 0o600) },
		"removed file":  func(folder string) error { return os.Remove(filepath.Join(folder, "lib", "two.dll")) },
		"renamed file": func(folder string) error {
			return os.Rename(filepath.Join(folder, "server"), filepath.Join(folder, "Zerver"))
		},
		"swapped files": func(folder string) error {
			return errors.Join(os.WriteFile(filepath.Join(folder, "lib", "one.dll"), []byte("second"), 0o600), os.WriteFile(filepath.Join(folder, "lib", "two.dll"), []byte("first"), 0o600))
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			directory := NewDirectory(filepath.Join(t.TempDir(), "backends"))
			installation := putInPlace(t, directory, "0011aabb", files)
			expectFileState(t, directory, installation, FilesReady)
			if err := change(filepath.Dir(directory.ExecutablePath(installation))); err != nil {
				t.Fatal(err)
			}
			expectFileState(t, directory, installation, FilesChanged)
		})
	}
}

func TestALinkInsideAManagedFolderCountsAsAChange(t *testing.T) {
	directory := NewDirectory(filepath.Join(t.TempDir(), "backends"))
	installation := putInPlace(t, directory, "0011aabb", map[string]string{"server": "program", "lib/one": "same content"})
	libraries := filepath.Join(filepath.Dir(directory.ExecutablePath(installation)), "lib")
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.Rename(libraries, outside); err != nil {
		t.Fatal(err)
	}
	linkDirectory(t, outside, libraries)
	expectFileState(t, directory, installation, FilesChanged)

	folders := createFolders(t, directory)
	if err := errors.Join(folders.MoveToTrash(installation), folders.EmptyTrash(installation.ID)); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(outside, "one")); err != nil || string(content) != "same content" {
		t.Fatalf("deleting the installation followed the link: %q, %v", content, err)
	}
}

func TestMissingFoldersAreReportedAsMissing(t *testing.T) {
	directory := NewDirectory(filepath.Join(t.TempDir(), "backends"))
	installation := putInPlace(t, directory, "0011aabb", map[string]string{"server": "program"})
	if err := os.RemoveAll(filepath.Dir(directory.ExecutablePath(installation))); err != nil {
		t.Fatal(err)
	}
	expectFileState(t, directory, installation, FilesMissing)
	if err := os.RemoveAll(directory.Path()); err != nil {
		t.Fatal(err)
	}
	expectFileState(t, directory, installation, FilesMissing)
}

func TestAManagementFolderThatIsALinkIsRefused(t *testing.T) {
	outside := t.TempDir()
	link := filepath.Join(t.TempDir(), "backends")
	linkDirectory(t, outside, link)
	if folders, err := NewDirectory(link).Create(); err == nil {
		folders.Close()
		t.Fatal("a linked management folder was opened")
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("something was written behind the link: %v (%v)", entries, err)
	}
}

func TestABackendFolderThatIsALinkIsRefused(t *testing.T) {
	outside := t.TempDir()
	directory := NewDirectory(filepath.Join(t.TempDir(), "backends"))
	folders := createFolders(t, directory)
	linkDirectory(t, outside, filepath.Join(directory.Path(), "llama-server"))
	staging, err := folders.Stage("operation")
	if err != nil {
		t.Fatal(err)
	}
	if err := staging.MoveInto(t.Context(), "llama-server/b1-0011aabb"); err == nil {
		t.Fatal("an installation was moved through a link")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("something was written behind the link: %v", entries)
	}
}

func TestAFinishedFolderIsNeverReplaced(t *testing.T) {
	directory := NewDirectory(filepath.Join(t.TempDir(), "backends"))
	installation := putInPlace(t, directory, "0011aabb", map[string]string{"server": "program"})
	staging, err := createFolders(t, directory).Stage("second")
	if err != nil {
		t.Fatal(err)
	}
	if err := staging.MoveInto(t.Context(), installation.Folder); err == nil {
		t.Fatal("a second installation replaced a finished folder")
	}
	expectFileState(t, directory, installation, FilesReady)
}

func TestManagedFoldersArePrivateOnUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows folders inherit their rights")
	}
	directory := NewDirectory(filepath.Join(t.TempDir(), "backends"))
	installation := putInPlace(t, directory, "0011aabb", map[string]string{"server": "program"})
	folder := filepath.Dir(directory.ExecutablePath(installation))
	for _, path := range []string{directory.Path(), filepath.Dir(folder), folder} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Errorf("%s has mode %v (%v), want 0700", path, info.Mode().Perm(), err)
		}
	}
}

func TestOnlyTheFolderOfAnUnfinishedInstallationIsRemoved(t *testing.T) {
	directory := NewDirectory(filepath.Join(t.TempDir(), "backends"))
	finished := putInPlace(t, directory, "0011aabb", map[string]string{"server": "program"})
	unfinished := putInPlace(t, directory, "ccddeeff", map[string]string{"server": "program"})
	folders := createFolders(t, directory)
	if err := folders.RemoveUnfinishedInstallation("llama-server", unfinished.ID); err != nil {
		t.Fatal(err)
	}
	expectFileState(t, directory, finished, FilesReady)
	expectFileState(t, directory, unfinished, FilesMissing)
	if err := folders.RemoveUnfinishedInstallation("sd-server", finished.ID); err != nil {
		t.Fatalf("a backend without a folder: %v", err)
	}
}

func TestTrashCanBeRestoredAndEmptied(t *testing.T) {
	directory := NewDirectory(filepath.Join(t.TempDir(), "backends"))
	installation := putInPlace(t, directory, "0011aabb", map[string]string{"server": "program", "lib/one": "one"})
	folders := createFolders(t, directory)
	if err := folders.MoveToTrash(installation); err != nil {
		t.Fatal(err)
	}
	expectFileState(t, directory, installation, FilesMissing)
	if err := folders.RestoreFromTrash(installation); err != nil {
		t.Fatal(err)
	}
	expectFileState(t, directory, installation, FilesReady)
	for range 2 {
		if err := errors.Join(folders.MoveToTrash(installation), folders.EmptyTrash(installation.ID)); err != nil {
			t.Fatalf("deleting must be repeatable: %v", err)
		}
	}
	if left, err := folders.TrashedInstallations(); err != nil || len(left) != 0 {
		t.Fatalf("trash still holds %v (%v)", left, err)
	}
	if _, err := os.Stat(directory.ExecutablePath(installation)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the program still exists: %v", err)
	}
}

func TestHashingStopsWhenCancelled(t *testing.T) {
	directory := NewDirectory(filepath.Join(t.TempDir(), "backends"))
	installation := putInPlace(t, directory, "0011aabb", map[string]string{"server": strings.Repeat("x", 4<<20)})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if state, err := directory.CheckFiles(ctx, installation); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %q, %v, want cancellation", state, err)
	}
}
