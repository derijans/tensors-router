package backendarchive

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/backendarchive/archivetest"
)

func TestExtractZipPayloadRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "payload.zip")
	if err := os.WriteFile(archivePath, archivetest.Zip(t, archivetest.Entry{Name: "link", LinkTarget: "target"}), 0o644); err != nil {
		t.Fatal(err)
	}

	err := unpack(t, archivePath, FormatZip, filepath.Join(dir, "out"), DefaultLimits())
	if err == nil {
		t.Fatalf("expected symlink rejection")
	}
	if !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestExtractTarGzPayloadRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "payload.tar.gz")
	if err := os.WriteFile(archivePath, archivetest.TarGz(t, archivetest.Entry{Name: "link", LinkTarget: "target"}), 0o644); err != nil {
		t.Fatal(err)
	}

	err := unpack(t, archivePath, FormatTarGz, filepath.Join(dir, "out"), DefaultLimits())
	if err == nil {
		t.Fatalf("expected symlink rejection")
	}
	if !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestExtractZipPayloadRejectsTraversalEntryName(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "payload.zip")
	if err := os.WriteFile(archivePath, archivetest.Zip(t, archivetest.Entry{Name: "../evil", Content: "evil"}), 0o644); err != nil {
		t.Fatal(err)
	}

	err := unpack(t, archivePath, FormatZip, filepath.Join(dir, "out"), DefaultLimits())
	if err == nil {
		t.Fatalf("expected traversal entry rejection")
	}
	if !strings.Contains(err.Error(), "safe relative path") {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestExtractTarGzPayloadRejectsTraversalEntryName(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "payload.tar.gz")
	if err := os.WriteFile(archivePath, archivetest.TarGz(t, archivetest.Entry{Name: "../evil", Content: "evil"}), 0o644); err != nil {
		t.Fatal(err)
	}

	err := unpack(t, archivePath, FormatTarGz, filepath.Join(dir, "out"), DefaultLimits())
	if err == nil {
		t.Fatalf("expected traversal entry rejection")
	}
	if !strings.Contains(err.Error(), "safe relative path") {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestArchiveEntryOutputNameRejectsDriveQualifiedPath(t *testing.T) {
	if _, err := cleanEntryPath("C:/outside", DefaultLimits().PathLength); err == nil {
		t.Fatalf("expected drive-qualified path rejection")
	}
}

func TestWriteExtractedFileRejectsSymlinkParent(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "target"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target", filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	err := openTestRoot(t, root).writeFile("link/file", strings.NewReader("evil"), 0o644)
	if err == nil {
		t.Fatalf("expected symlink parent rejection")
	}
	if !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("unexpected error %v", err)
	}
	if fileExists(filepath.Join(root, "target", "file")) {
		t.Fatalf("file was written through symlink parent")
	}
}

func TestWriteExtractedFileDoesNotFollowSymlinkLeaf(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "target"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target", filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	if err := openTestRoot(t, root).writeFile("link", strings.NewReader("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	assertFileContent(t, filepath.Join(root, "target"), "old")
	assertFileContent(t, filepath.Join(root, "link"), "new")
	info, err := os.Lstat(filepath.Join(root, "link"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("symlink leaf was not replaced")
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func assertFileContent(t *testing.T, path string, expected string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != expected {
		t.Fatalf("unexpected content for %s: %q", path, string(content))
	}
}

func openTestRoot(t *testing.T, directory string) extractionRoot {
	t.Helper()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return extractionRoot{root: root, budget: newByteBudget(context.Background(), DefaultLimits().UnpackedBytes)}
}

func unpack(t *testing.T, archivePath string, format Format, outputDir string, limits Limits) error {
	t.Helper()
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		t.Fatal(err)
	}
	archive, err := Inspect(context.Background(), archivePath, format, limits)
	if err != nil {
		return err
	}
	return archive.Extract(context.Background(), Extraction{Destination: openTestRoot(t, outputDir).root})
}
