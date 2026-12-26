package backendinventory

import (
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"errors"
	"fmt"
	"io"
	"slices"
)

type Platform struct {
	OS           string
	Architecture string
}

func (platform Platform) String() string {
	return platform.OS + "/" + platform.Architecture
}

var errNotAProgram = errors.New("the file is not a program for Windows, Linux or macOS")

func CheckExecutable(content io.ReaderAt, want Platform) (err error) {
	defer refuseHeaderThatPanicsTheParser(&err)
	platforms, err := programPlatforms(content)
	if err != nil {
		return err
	}
	if !slices.Contains(platforms, want) {
		return fmt.Errorf("the program was built for %s, but this node needs %s", platforms[0], want)
	}
	return nil
}

func refuseHeaderThatPanicsTheParser(err *error) {
	if recover() != nil {
		*err = errNotAProgram
	}
}

func programPlatforms(content io.ReaderAt) ([]Platform, error) {
	if program, err := pe.NewFile(content); err == nil {
		return windowsPlatform(program)
	}
	if program, err := elf.NewFile(content); err == nil {
		return linuxPlatform(program)
	}
	if program, err := macho.NewFile(content); err == nil {
		return macPlatforms(program)
	}
	if universal, err := macho.NewFatFile(content); err == nil {
		programs := make([]*macho.File, len(universal.Arches))
		for index, architecture := range universal.Arches {
			programs[index] = architecture.File
		}
		return macPlatforms(programs...)
	}
	return nil, errNotAProgram
}

func windowsPlatform(program *pe.File) ([]Platform, error) {
	if program.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 || program.Characteristics&pe.IMAGE_FILE_DLL != 0 {
		return nil, errors.New("the file is a Windows library, not a program")
	}
	architectures := map[uint16]string{pe.IMAGE_FILE_MACHINE_AMD64: "amd64", pe.IMAGE_FILE_MACHINE_ARM64: "arm64", pe.IMAGE_FILE_MACHINE_I386: "386", pe.IMAGE_FILE_MACHINE_ARMNT: "arm"}
	return []Platform{{OS: "windows", Architecture: knownArchitecture(architectures, program.Machine)}}, nil
}

func linuxPlatform(program *elf.File) ([]Platform, error) {
	if !isELFProgram(program) {
		return nil, errors.New("the file is a library, not a program")
	}
	if program.OSABI != elf.ELFOSABI_NONE && program.OSABI != elf.ELFOSABI_LINUX {
		return []Platform{{OS: program.OSABI.String(), Architecture: program.Machine.String()}}, nil
	}
	architectures := map[elf.Machine]string{elf.EM_X86_64: "amd64", elf.EM_AARCH64: "arm64", elf.EM_386: "386", elf.EM_ARM: "arm"}
	return []Platform{{OS: "linux", Architecture: knownArchitecture(architectures, program.Machine)}}, nil
}

func isELFProgram(program *elf.File) bool {
	if program.Type == elf.ET_EXEC {
		return true
	}
	if program.Type != elf.ET_DYN {
		return false
	}
	namesAnInterpreter := slices.ContainsFunc(program.Progs, func(segment *elf.Prog) bool { return segment.Type == elf.PT_INTERP })
	return namesAnInterpreter || isStaticPositionIndependent(program)
}

func isStaticPositionIndependent(program *elf.File) bool {
	flags, err := program.DynValue(elf.DT_FLAGS_1)
	return err == nil && slices.ContainsFunc(flags, func(value uint64) bool { return elf.DynFlag1(value)&elf.DF_1_PIE != 0 })
}

func macPlatforms(programs ...*macho.File) ([]Platform, error) {
	architectures := map[macho.Cpu]string{macho.CpuAmd64: "amd64", macho.CpuArm64: "arm64"}
	platforms := make([]Platform, 0, len(programs))
	for _, program := range programs {
		if program.Type == macho.TypeExec {
			platforms = append(platforms, Platform{OS: "darwin", Architecture: knownArchitecture(architectures, program.Cpu)})
		}
	}
	if len(platforms) == 0 {
		return nil, errors.New("the file is a macOS library, not a program")
	}
	return platforms, nil
}

func knownArchitecture[M comparable](architectures map[M]string, machine M) string {
	if architecture, known := architectures[machine]; known {
		return architecture
	}
	return fmt.Sprintf("CPU type %v", machine)
}
