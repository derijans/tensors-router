package programtest

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
)

const (
	portableExecutableOffset = 0x40
	elfHeaderBytes           = 64
	elfSegmentBytes          = 56
	machMagic64              = 0xfeedfacf
)

func Windows(machine uint16, characteristics uint16) []byte {
	header := make([]byte, portableExecutableOffset)
	copy(header, "MZ")
	binary.LittleEndian.PutUint32(header[0x3c:], portableExecutableOffset)
	content := bytes.NewBuffer(header)
	content.WriteString("PE\x00\x00")
	write(content, pe.FileHeader{Machine: machine, Characteristics: characteristics})
	return padded(content)
}

func ELF(machine elf.Machine, kind elf.Type, segments ...elf.ProgType) []byte {
	header := elf.Header64{
		Type: uint16(kind), Machine: uint16(machine), Version: uint32(elf.EV_CURRENT),
		Ehsize: elfHeaderBytes, Phentsize: elfSegmentBytes, Phnum: uint16(len(segments)), Phoff: elfHeaderBytes,
	}
	copy(header.Ident[:], elf.ELFMAG)
	header.Ident[elf.EI_CLASS] = byte(elf.ELFCLASS64)
	header.Ident[elf.EI_DATA] = byte(elf.ELFDATA2LSB)
	header.Ident[elf.EI_VERSION] = byte(elf.EV_CURRENT)
	content := &bytes.Buffer{}
	write(content, header)
	for _, segment := range segments {
		write(content, elf.Prog64{Type: uint32(segment)})
	}
	return padded(content)
}

func MacOS(cpu macho.Cpu, kind macho.Type) []byte {
	content := &bytes.Buffer{}
	write(content, macho.FileHeader{Magic: machMagic64, Cpu: cpu, Type: kind})
	return padded(content)
}

func write(content *bytes.Buffer, value any) {
	_ = binary.Write(content, binary.LittleEndian, value)
}

func padded(content *bytes.Buffer) []byte {
	content.Write(make([]byte, 512))
	return content.Bytes()
}
