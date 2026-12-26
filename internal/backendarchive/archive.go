package backendarchive

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
)

type Archive struct {
	path   string
	format Format
	limits Limits
	names  []string
	files  []string

	unpackedBytes int64
}

type Extraction struct {
	Destination            *os.Root
	StripTopLevelDirectory bool
	AvailableBytes         int64
	RefuseChangedFiles     bool
}

func Inspect(ctx context.Context, archivePath string, format Format, limits Limits) (*Archive, error) {
	archive := &Archive{path: archivePath, format: format, limits: limits}
	contents := newInventory(limits)
	err := archive.walk(ctx, func(entry archiveEntry, _ io.Reader) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, _, err := contents.admit(entry)
		return err
	})
	if err != nil {
		return nil, err
	}
	copies, err := contents.linkCopies()
	if err != nil {
		return nil, err
	}
	archive.unpackedBytes = contents.unpackedBytes(copies)
	archive.names = contents.names
	for _, name := range contents.names {
		if contents.kinds[name] != directoryEntry {
			archive.files = append(archive.files, name)
		}
	}
	return archive, nil
}

func (archive *Archive) walk(ctx context.Context, visit entryVisitor) error {
	switch archive.format {
	case FormatZip:
		return walkZip(archive.path, visit)
	case FormatTarGz:
		return walkTarGz(ctx, archive.path, archive.limits, visit)
	default:
		return fmt.Errorf("unsupported archive format %q", archive.format)
	}
}

func (archive *Archive) UnpackedBytes() int64 {
	return archive.unpackedBytes
}

func (archive *Archive) TopLevelDirectory() (string, bool) {
	if len(archive.files) == 0 {
		return "", false
	}
	topLevel, _, isNested := strings.Cut(archive.files[0], "/")
	if !isNested {
		return "", false
	}
	for _, name := range archive.names {
		if name != topLevel && !strings.HasPrefix(name, topLevel+"/") {
			return "", false
		}
	}
	return topLevel, true
}

func (archive *Archive) Extract(ctx context.Context, extraction Extraction) error {
	strippedPrefix := ""
	if extraction.StripTopLevelDirectory {
		topLevel, exists := archive.TopLevelDirectory()
		if !exists {
			return fmt.Errorf("archive has no single top-level directory to strip")
		}
		strippedPrefix = topLevel + "/"
	}
	limits := archive.limits
	if extraction.AvailableBytes > 0 {
		limits.UnpackedBytes = min(limits.UnpackedBytes, extraction.AvailableBytes)
	}
	contents := newInventory(limits)
	output := extractionRoot{root: extraction.Destination, budget: newByteBudget(ctx, limits.UnpackedBytes), strippedPrefix: strippedPrefix, refuseChangedFiles: extraction.RefuseChangedFiles}
	err := archive.walk(ctx, func(entry archiveEntry, content io.Reader) error {
		name, admitted, err := contents.admit(entry)
		if err != nil || !admitted {
			return err
		}
		switch entry.kind {
		case directoryEntry:
			return output.writeDirectory(name)
		case fileEntry:
			return output.writeFile(name, content, extractedFileMode(entry.mode))
		default:
			return nil
		}
	})
	if err != nil {
		return err
	}
	copies, err := contents.linkCopies()
	if err != nil {
		return err
	}
	for _, link := range copies {
		if err := output.copyFile(link.source, link.name); err != nil {
			return err
		}
	}
	return nil
}
