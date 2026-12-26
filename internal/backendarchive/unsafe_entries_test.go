package backendarchive

import (
	"archive/tar"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/backendarchive/archivetest"
)

type archiveBuilder struct {
	format Format
	build  func(testing.TB, ...archivetest.Entry) []byte
}

var archiveBuilders = []archiveBuilder{{FormatZip, archivetest.Zip}, {FormatTarGz, archivetest.TarGz}}

func saveArchive(t *testing.T, content []byte) string {
	t.Helper()
	archivePath := filepath.Join(t.TempDir(), "payload")
	if err := os.WriteFile(archivePath, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return archivePath
}

func assertNothingWritten(t *testing.T, directory string) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("a refused archive left %v behind", entries)
	}
}

func TestUnsafeEntriesAreRefusedBeforeAnythingIsWritten(t *testing.T) {
	safe := archivetest.Entry{Name: "server", Content: "server"}
	file := func(name string) archivetest.Entry { return archivetest.Entry{Name: name, Content: "content"} }
	link := func(name string, target string) archivetest.Entry {
		return archivetest.Entry{Name: name, LinkTarget: target}
	}
	tests := []struct {
		name    string
		entries []archivetest.Entry
		want    string
	}{
		{"parent directory", []archivetest.Entry{file("../x")}, "safe relative path"},
		{"parent directory inside a path", []archivetest.Entry{file("lib/../../x")}, "safe relative path"},
		{"parent directory with backslashes", []archivetest.Entry{file(`..\x`)}, "safe relative path"},
		{"absolute path", []archivetest.Entry{file("/etc/x")}, "safe relative path"},
		{"network path", []archivetest.Entry{file(`\\host\share\x`)}, "safe relative path"},
		{"drive path", []archivetest.Entry{file(`C:\x`)}, "safe relative path"},
		{"alternate data stream", []archivetest.Entry{file("file:stream")}, "safe relative path"},
		{"device name", []archivetest.Entry{file("CON")}, "reserved Windows device name"},
		{"device name with extension", []archivetest.Entry{file("lib/nul.dll")}, "reserved Windows device name"},
		{"device name as directory", []archivetest.Entry{file("com1/x")}, "reserved Windows device name"},
		{"device name with superscript digit", []archivetest.Entry{file("LPT².txt")}, "reserved Windows device name"},
		{"device name with space before extension", []archivetest.Entry{file("aux .txt")}, "reserved Windows device name"},
		{"trailing dot", []archivetest.Entry{file("server.")}, "ends in a dot or space"},
		{"trailing space in directory", []archivetest.Entry{file("lib /x")}, "ends in a dot or space"},
		{"control character", []archivetest.Entry{file("a\x01b")}, "unreadable characters"},
		{"files differing in case", []archivetest.Entry{file("A.dll"), file("a.dll")}, "collides"},
		{"directories differing in case", []archivetest.Entry{file("Lib/x"), file("lib/y")}, "collides"},
		{"same file twice", []archivetest.Entry{file("x"), file("x")}, "collides"},
		{"file used as directory", []archivetest.Entry{file("x"), file("x/y")}, "collides"},
		{"link replacing a file", []archivetest.Entry{file("x"), link("x", "server")}, "collides"},
		{"link to parent directory", []archivetest.Entry{link("lib/x", "../server")}, "not supported"},
		{"link to absolute path", []archivetest.Entry{link("x", "/etc/passwd")}, "not supported"},
		{"link into another directory", []archivetest.Entry{file("lib/a"), link("x", "lib/a")}, "not supported"},
		{"link into another directory with backslash", []archivetest.Entry{file("lib/a"), link("x", `lib\a`)}, "not supported"},
		{"link to a file outside the archive", []archivetest.Entry{link("x", "missing")}, "not supported"},
		{"link to a directory", []archivetest.Entry{file("lib/a"), link("x", "lib")}, "not supported"},
		{"link to itself", []archivetest.Entry{link("x", "x")}, "not supported"},
		{"links in a loop", []archivetest.Entry{link("x", "y"), link("y", "x")}, "not supported"},
		{"link to a stream of a file", []archivetest.Entry{link("x", "server:stream")}, "not supported"},
	}
	for _, builder := range archiveBuilders {
		for _, test := range tests {
			t.Run(string(builder.format)+"/"+test.name, func(t *testing.T) {
				archivePath := saveArchive(t, builder.build(t, append([]archivetest.Entry{safe}, test.entries...)...))
				outputDir := t.TempDir()
				err := unpack(t, archivePath, builder.format, outputDir, DefaultLimits())
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("got error %v, want one containing %q", err, test.want)
				}
				assertNothingWritten(t, outputDir)
			})
		}
	}
}

func TestHardLinksAreRefused(t *testing.T) {
	archivePath := saveArchive(t, archivetest.TarGzHeaders(t,
		archivetest.TarEntry{Header: tar.Header{Name: "server", Mode: 0o755, Size: 6}, Content: "server"},
		archivetest.TarEntry{Header: tar.Header{Name: "copy", Typeflag: tar.TypeLink, Linkname: "server"}},
	))
	outputDir := t.TempDir()
	err := unpack(t, archivePath, FormatTarGz, outputDir, DefaultLimits())
	if err == nil || !strings.Contains(err.Error(), "hard link") {
		t.Fatalf("got error %v, want a hard link refusal", err)
	}
	assertNothingWritten(t, outputDir)
}

func TestNamesThatOnlyResembleUnsafeOnesAreAccepted(t *testing.T) {
	names := []string{"console.dll", "com10.dll", "null", "lib/.hidden", "LICENSE-LLVM-OpenMP", "libggml.so.1.3.0", "with space.txt"}
	entries := make([]archivetest.Entry, len(names))
	for index, name := range names {
		entries[index] = archivetest.Entry{Name: name, Content: name}
	}
	outputDir := t.TempDir()
	if err := unpack(t, saveArchive(t, archivetest.Zip(t, entries...)), FormatZip, outputDir, DefaultLimits()); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		assertFileContent(t, filepath.Join(outputDir, filepath.FromSlash(name)), name)
	}
}
