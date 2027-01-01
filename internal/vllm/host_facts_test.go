package vllm

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGlibcVersionsCompareNumerically(t *testing.T) {
	if !parseGlibcVersion("glibc 2.9\n").olderThan(glibcVersion{Major: 2, Minor: 39}) || parseGlibcVersion("glibc 2.41\n").olderThan(glibcVersion{Major: 2, Minor: 39}) {
		t.Fatal("glibc versions are compared wrongly")
	}
	if parseGlibcVersion("musl").known() {
		t.Fatal("an unrecognised C library was taken for glibc")
	}
}

func TestProcessorFlagsDecideAboutVectorInstructions(t *testing.T) {
	for _, test := range []struct {
		content string
		missing bool
	}{
		{"processor\t: 0\nflags\t\t: fpu sse4_2 avx2 bmi2\n", false},
		{"flags\t\t: fpu avx512f\n", false},
		{"flags\t\t: fpu sse4_2 avx\n", true},
		{"processor\t: 0\n", false},
	} {
		path := filepath.Join(t.TempDir(), "cpuinfo")
		if err := os.WriteFile(path, []byte(test.content), 0o600); err != nil {
			t.Fatal(err)
		}
		if vectorInstructionsMissing(path) != test.missing {
			t.Errorf("%q: expected missing=%v", test.content, test.missing)
		}
	}
}

func TestSharedLibraryIsFoundInArchitectureDirectories(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "x86_64-linux-gnu")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	patterns := []string{filepath.Join(root, "*-linux-gnu")}
	if sharedLibraryInstalled("libnuma.so.1", patterns) {
		t.Fatal("a missing library was reported as installed")
	}
	if err := os.WriteFile(filepath.Join(directory, "libnuma.so.1"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !sharedLibraryInstalled("libnuma.so.1", patterns) {
		t.Fatal("the library was not found")
	}
}
