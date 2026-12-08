package catalog

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeStampedFile(t *testing.T, dir string, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestStampedFileCacheEvictsLeastRecentlyUsedBeyondCapacity(t *testing.T) {
	dir := t.TempDir()
	reads := map[string]int{}
	cache := newStampedFileCache(2, func(path string) (string, error) {
		reads[path]++
		return filepath.Base(path), nil
	})
	first, second, third := writeStampedFile(t, dir, "first"), writeStampedFile(t, dir, "second"), writeStampedFile(t, dir, "third")
	for _, path := range []string{first, second, first, third, first, second} {
		if value, err := cache.value(path); err != nil || value != filepath.Base(path) {
			t.Fatalf("value(%s)=%q err=%v", path, value, err)
		}
	}
	if reads[first] != 1 || reads[second] != 2 || reads[third] != 1 {
		t.Fatalf("reads=%v, want only the least recently used entry evicted", reads)
	}
}

func TestStampedFileCacheDoesNotKeepFailedReads(t *testing.T) {
	path := writeStampedFile(t, t.TempDir(), "flaky")
	calls := 0
	cache := newStampedFileCache(4, func(string) (string, error) {
		calls++
		if calls == 1 {
			return "", errors.New("busy")
		}
		return "ready", nil
	})
	if _, err := cache.value(path); err == nil {
		t.Fatal("first read error was swallowed")
	}
	if value, err := cache.value(path); err != nil || value != "ready" {
		t.Fatalf("value=%q err=%v, want a fresh read after a failure", value, err)
	}
}

func TestStampedFileCacheRejectsMissingFilesAndDirectories(t *testing.T) {
	dir := t.TempDir()
	cache := newStampedFileCache(4, func(string) (string, error) {
		t.Fatal("reader called for a path that is not a regular file")
		return "", nil
	})
	for _, path := range []string{"", dir, filepath.Join(dir, "missing")} {
		if _, err := cache.value(path); err == nil {
			t.Fatalf("value(%q) succeeded", path)
		}
	}
}
