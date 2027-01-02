package vllm

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type HostFacts struct {
	Glibc                     glibcVersion
	NUMALibraryMissing        bool
	VectorInstructionsMissing bool
	CXXCompilerMissing        bool
}

type glibcVersion struct {
	Major int
	Minor int
}

func (version glibcVersion) String() string {
	return fmt.Sprintf("%d.%d", version.Major, version.Minor)
}

func (version glibcVersion) known() bool {
	return version.Major > 0
}

func (version glibcVersion) olderThan(other glibcVersion) bool {
	return version.Major < other.Major || version.Major == other.Major && version.Minor < other.Minor
}

func linuxHostFacts(ctx context.Context, architecture string) HostFacts {
	return HostFacts{
		Glibc:                     installedGlibc(ctx),
		NUMALibraryMissing:        !sharedLibraryInstalled("libnuma.so.1", sharedLibraryDirectories()),
		VectorInstructionsMissing: architecture == "amd64" && vectorInstructionsMissing("/proc/cpuinfo"),
		CXXCompilerMissing:        !executableExists("g++"),
	}
}

func installedGlibc(ctx context.Context) glibcVersion {
	path, err := findExecutable("getconf")
	if err != nil {
		return glibcVersion{}
	}
	queryContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(queryContext, path, "GNU_LIBC_VERSION").Output()
	if err != nil {
		return glibcVersion{}
	}
	return parseGlibcVersion(string(output))
}

func parseGlibcVersion(output string) glibcVersion {
	var version glibcVersion
	if _, err := fmt.Sscanf(strings.TrimSpace(output), "glibc %d.%d", &version.Major, &version.Minor); err != nil {
		return glibcVersion{}
	}
	return version
}

func sharedLibraryDirectories() []string {
	patterns := []string{"/lib", "/lib64", "/usr/lib", "/usr/lib64", "/usr/local/lib", "/usr/local/lib64", "/lib/*-linux-gnu", "/usr/lib/*-linux-gnu"}
	return append(filepath.SplitList(os.Getenv("LD_LIBRARY_PATH")), patterns...)
}

func sharedLibraryInstalled(name string, directoryPatterns []string) bool {
	for _, pattern := range directoryPatterns {
		if matches, err := filepath.Glob(filepath.Join(pattern, name)); err == nil && len(matches) > 0 {
			return true
		}
	}
	return false
}

func vectorInstructionsMissing(processorInformationPath string) bool {
	content, err := os.ReadFile(processorInformationPath)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(content), "\n") {
		name, flags, found := strings.Cut(line, ":")
		if !found || strings.TrimSpace(name) != "flags" {
			continue
		}
		for _, flag := range strings.Fields(flags) {
			if flag == "avx2" || flag == "avx512f" {
				return false
			}
		}
		return true
	}
	return false
}
