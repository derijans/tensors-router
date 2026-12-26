package backendarchive

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"io"
	"os"
)

const tarFramingBytesPerEntry = 2048

func walkTarGz(ctx context.Context, archivePath string, limits Limits, visit entryVisitor) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	decompressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer decompressed.Close()

	streamBudget := newByteBudget(ctx, limits.UnpackedBytes+int64(limits.Entries)*tarFramingBytesPerEntry)
	archive := tar.NewReader(streamBudget.meter(decompressed))
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		entry := archiveEntry{name: header.Name, kind: tarEntryKind(header.Typeflag), mode: header.FileInfo().Mode(), declaredSize: header.Size, linkTarget: header.Linkname}
		if err := visit(entry, archive); err != nil {
			return err
		}
	}
}

func tarEntryKind(typeFlag byte) entryKind {
	switch typeFlag {
	case tar.TypeReg:
		return fileEntry
	case tar.TypeDir:
		return directoryEntry
	case tar.TypeSymlink:
		return symlinkEntry
	case tar.TypeLink:
		return hardLinkEntry
	default:
		return ignoredEntry
	}
}
