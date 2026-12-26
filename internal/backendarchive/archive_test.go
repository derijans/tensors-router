package backendarchive

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"tensors-router/internal/backendarchive/archivetest"
)

func linuxServerEntries() []archivetest.Entry {
	return []archivetest.Entry{
		{Name: "llama-b1/libllama.so", LinkTarget: "libllama.so.1"},
		{Name: "llama-b1/libllama.so.1", LinkTarget: "libllama.so.1.2.0"},
		{Name: "llama-b1/libllama.so.1.2.0", Content: "library"},
		{Name: "llama-b1/llama-server", Content: "server"},
	}
}

func TestLinkedLibrariesBecomeCopies(t *testing.T) {
	for _, builder := range archiveBuilders {
		t.Run(string(builder.format), func(t *testing.T) {
			outputDir := t.TempDir()
			if err := unpack(t, saveArchive(t, builder.build(t, linuxServerEntries()...)), builder.format, outputDir, DefaultLimits()); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"libllama.so", "libllama.so.1", "libllama.so.1.2.0"} {
				path := filepath.Join(outputDir, "llama-b1", name)
				assertFileContent(t, path, "library")
				info, err := os.Lstat(path)
				if err != nil {
					t.Fatal(err)
				}
				if !info.Mode().IsRegular() {
					t.Fatalf("%s was written as %v, not as a regular file", name, info.Mode())
				}
			}
		})
	}
}

func TestStrippingRemovesOnlyASharedTopLevelDirectory(t *testing.T) {
	ctx := context.Background()
	for _, builder := range archiveBuilders {
		wrapped, err := Inspect(ctx, saveArchive(t, builder.build(t, linuxServerEntries()...)), builder.format, DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		outputDir := t.TempDir()
		if err := wrapped.Extract(ctx, Extraction{Destination: openTestRoot(t, outputDir).root, StripTopLevelDirectory: true}); err != nil {
			t.Fatal(err)
		}
		assertFileContent(t, filepath.Join(outputDir, "llama-server"), "server")
		assertFileContent(t, filepath.Join(outputDir, "libllama.so"), "library")

		unwrapped, err := Inspect(ctx, saveArchive(t, builder.build(t, append(linuxServerEntries(), archivetest.Entry{Name: "start-server.sh", Content: "script"})...)), builder.format, DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		outputDir = t.TempDir()
		if err := unwrapped.Extract(ctx, Extraction{Destination: openTestRoot(t, outputDir).root, StripTopLevelDirectory: true}); err == nil {
			t.Fatalf("%s: stripped a top-level directory that not every entry shares", builder.format)
		}
		assertNothingWritten(t, outputDir)
	}
}

func TestExecutableLookupPrefersTheConfiguredPathThenTheShallowestOne(t *testing.T) {
	archivePath := saveArchive(t, archivetest.Zip(t,
		archivetest.Entry{Name: "tools/deep/server", Content: "deep"},
		archivetest.Entry{Name: "bin/server", Content: "shallow"},
		archivetest.Entry{Name: "server.txt", Content: "notes"},
	))
	archive, err := Inspect(context.Background(), archivePath, FormatZip, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	isServer := func(fileName string) bool { return fileName == "server" }
	shallowest, found := archive.FindExecutable(ExecutableSearch{MatchesFileName: isServer, IsPreferredPath: func(string) bool { return false }})
	if !found || shallowest != "bin/server" {
		t.Fatalf("found %q, want bin/server", shallowest)
	}
	configured, found := archive.FindExecutable(ExecutableSearch{MatchesFileName: isServer, IsPreferredPath: func(path string) bool { return path == "tools/deep/server" }})
	if !found || configured != "tools/deep/server" {
		t.Fatalf("found %q, want the configured path", configured)
	}
	if name, found := archive.FindExecutable(ExecutableSearch{MatchesFileName: func(string) bool { return false }}); found {
		t.Fatalf("found %q although no name matches", name)
	}
}
