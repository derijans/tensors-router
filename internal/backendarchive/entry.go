package backendarchive

import (
	"io"
	"os"
)

type entryKind int

const (
	fileEntry entryKind = iota
	directoryEntry
	symlinkEntry
	hardLinkEntry
	ignoredEntry
)

type archiveEntry struct {
	name         string
	kind         entryKind
	mode         os.FileMode
	declaredSize int64
	linkTarget   string
}

type entryVisitor func(entry archiveEntry, content io.Reader) error

func extractedFileMode(mode os.FileMode) os.FileMode {
	if mode.Perm()&0o111 != 0 {
		return 0o755
	}
	return 0o644
}
