package backendinventory

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"os"
	"runtime"
	"strings"
	"testing"

	"tensors-router/internal/backendinventory/programtest"
)

func TestTheRunningTestProgramIsAccepted(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer program.Close()
	if err := CheckExecutable(program, Platform{OS: runtime.GOOS, Architecture: runtime.GOARCH}); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyProgramsForTheNodeAreAccepted(t *testing.T) {
	const program = pe.IMAGE_FILE_EXECUTABLE_IMAGE
	windows, linux, mac := Platform{"windows", "amd64"}, Platform{"linux", "amd64"}, Platform{"darwin", "arm64"}
	tests := []struct {
		name    string
		content []byte
		node    Platform
		refusal string
	}{
		{"windows program", programtest.Windows(pe.IMAGE_FILE_MACHINE_AMD64, program), windows, ""},
		{"windows program for arm64", programtest.Windows(pe.IMAGE_FILE_MACHINE_ARM64, program), windows, "windows/arm64"},
		{"windows library", programtest.Windows(pe.IMAGE_FILE_MACHINE_AMD64, program|pe.IMAGE_FILE_DLL), windows, "library"},
		{"windows program on linux", programtest.Windows(pe.IMAGE_FILE_MACHINE_AMD64, program), linux, "built for windows/amd64"},
		{"linux program", programtest.ELF(elf.EM_X86_64, elf.ET_EXEC), linux, ""},
		{"position independent linux program", programtest.ELF(elf.EM_X86_64, elf.ET_DYN, elf.PT_INTERP), linux, ""},
		{"linux library", programtest.ELF(elf.EM_X86_64, elf.ET_DYN, elf.PT_LOAD), linux, "library"},
		{"linux object file", programtest.ELF(elf.EM_X86_64, elf.ET_REL), linux, "library"},
		{"linux program for arm64", programtest.ELF(elf.EM_AARCH64, elf.ET_EXEC), linux, "linux/arm64"},
		{"linux program for another cpu", programtest.ELF(elf.EM_RISCV, elf.ET_EXEC), linux, "EM_RISCV"},
		{"linux program on windows", programtest.ELF(elf.EM_X86_64, elf.ET_EXEC), windows, "built for linux/amd64"},
		{"mac program", programtest.MacOS(macho.CpuArm64, macho.TypeExec), mac, ""},
		{"mac library", programtest.MacOS(macho.CpuArm64, macho.TypeDylib), mac, "library"},
		{"mac program for intel", programtest.MacOS(macho.CpuAmd64, macho.TypeExec), mac, "darwin/amd64"},
		{"text named exe", []byte("this is not a program, whatever its name says"), windows, "not a program"},
		{"script", []byte("#!/bin/sh\nexec llama-server\n"), linux, "not a program"},
		{"empty file", nil, windows, "not a program"},
		{"cut off header", programtest.ELF(elf.EM_X86_64, elf.ET_EXEC)[:20], linux, "not a program"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := CheckExecutable(bytes.NewReader(test.content), test.node)
			if test.refusal == "" && err != nil {
				t.Fatalf("refused: %v", err)
			}
			if test.refusal != "" && (err == nil || !strings.Contains(err.Error(), test.refusal)) {
				t.Fatalf("got %v, want a refusal that names %q", err, test.refusal)
			}
		})
	}
}
