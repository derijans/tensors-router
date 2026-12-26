package backendarchive

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
)

const maximumLinkTargetBytes = 1024

func walkZip(archivePath string, visit entryVisitor) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, file := range reader.File {
		if err := visitZipFile(file, visit); err != nil {
			return err
		}
	}
	return nil
}

func visitZipFile(file *zip.File, visit entryVisitor) error {
	entry := archiveEntry{name: file.Name, kind: zipEntryKind(file.Mode()), mode: file.Mode(), declaredSize: declaredZipSize(file)}
	if entry.kind == ignoredEntry || entry.kind == directoryEntry {
		return visit(entry, bytes.NewReader(nil))
	}
	content, err := file.Open()
	if err != nil {
		return err
	}
	defer content.Close()
	if entry.kind == symlinkEntry {
		if entry.linkTarget, err = readLinkTarget(file.Name, content); err != nil {
			return err
		}
	}
	return visit(entry, content)
}

func zipEntryKind(mode os.FileMode) entryKind {
	switch {
	case mode.IsDir():
		return directoryEntry
	case mode.IsRegular():
		return fileEntry
	case mode&os.ModeSymlink != 0:
		return symlinkEntry
	default:
		return ignoredEntry
	}
}

func declaredZipSize(file *zip.File) int64 {
	return int64(min(file.UncompressedSize64, math.MaxInt64))
}

func readLinkTarget(name string, content io.Reader) (string, error) {
	target, err := io.ReadAll(io.LimitReader(content, maximumLinkTargetBytes+1))
	if err != nil {
		return "", err
	}
	if len(target) > maximumLinkTargetBytes {
		return "", fmt.Errorf("archive symlink %q is not supported: its target is too long", name)
	}
	return string(target), nil
}
