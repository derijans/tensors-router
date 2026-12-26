package backendarchive

import (
	"fmt"
	"path"
	"strings"
)

type inventory struct {
	limits        Limits
	entryCount    int
	declaredBytes int64
	names         []string
	spellings     map[string]string
	kinds         map[string]entryKind
	linkTargets   map[string]string
	fileSizes     map[string]int64
}

type linkCopy struct {
	name   string
	source string
}

func newInventory(limits Limits) *inventory {
	return &inventory{limits: limits, spellings: map[string]string{}, kinds: map[string]entryKind{}, linkTargets: map[string]string{}, fileSizes: map[string]int64{}}
}

func (inventory *inventory) admit(entry archiveEntry) (string, bool, error) {
	inventory.entryCount++
	if inventory.entryCount > inventory.limits.Entries {
		return "", false, fmt.Errorf("%w: more than %d entries", ErrLimitExceeded, inventory.limits.Entries)
	}
	if entry.kind == ignoredEntry {
		return "", false, nil
	}
	if entry.kind == hardLinkEntry {
		return "", false, fmt.Errorf("archive hard link %q is not supported", entry.name)
	}
	name, err := cleanEntryPath(entry.name, inventory.limits.PathLength)
	if err != nil || name == "." {
		return "", false, err
	}
	if err := inventory.countDeclaredBytes(entry); err != nil {
		return "", false, err
	}
	if err := inventory.claim(name, entry.kind); err != nil {
		return "", false, err
	}
	if entry.kind == symlinkEntry {
		if problem := unsafeNameProblem(entry.linkTarget); problem != "" || strings.ContainsAny(entry.linkTarget, `/\`) {
			return "", false, unsupportedLinkError(name, "its target is not a plain file name")
		}
		inventory.linkTargets[name] = path.Join(path.Dir(name), entry.linkTarget)
	}
	if entry.kind == fileEntry {
		inventory.fileSizes[name] = entry.declaredSize
	}
	inventory.names = append(inventory.names, name)
	return name, true, nil
}

func (inventory *inventory) unpackedBytes(copies []linkCopy) int64 {
	total := inventory.declaredBytes
	for _, link := range copies {
		total += inventory.fileSizes[link.source]
	}
	return total
}

func (inventory *inventory) countDeclaredBytes(entry archiveEntry) error {
	if entry.kind != fileEntry {
		return nil
	}
	if entry.declaredSize < 0 || entry.declaredSize > inventory.limits.UnpackedBytes-inventory.declaredBytes {
		return fmt.Errorf("%w: more than %d unpacked bytes", ErrLimitExceeded, inventory.limits.UnpackedBytes)
	}
	inventory.declaredBytes += entry.declaredSize
	return nil
}

func (inventory *inventory) claim(name string, kind entryKind) error {
	for index, character := range name {
		if character != '/' {
			continue
		}
		if err := inventory.claimDirectory(name[:index], name); err != nil {
			return err
		}
	}
	if kind == directoryEntry {
		return inventory.claimDirectory(name, name)
	}
	key := caseInsensitiveKey(name)
	if existing, taken := inventory.spellings[key]; taken {
		return fmt.Errorf("archive entry %q collides with %q", name, existing)
	}
	inventory.spellings[key] = name
	inventory.kinds[name] = kind
	return nil
}

func (inventory *inventory) claimDirectory(directory string, entryName string) error {
	key := caseInsensitiveKey(directory)
	existing, taken := inventory.spellings[key]
	if taken && (existing != directory || inventory.kinds[existing] != directoryEntry) {
		return fmt.Errorf("archive entry %q collides with %q", entryName, existing)
	}
	inventory.spellings[key] = directory
	inventory.kinds[directory] = directoryEntry
	return nil
}

func (inventory *inventory) linkCopies() ([]linkCopy, error) {
	copies := make([]linkCopy, 0, len(inventory.linkTargets))
	for _, name := range inventory.names {
		if inventory.kinds[name] != symlinkEntry {
			continue
		}
		source, err := inventory.linkedFile(name)
		if err != nil {
			return nil, err
		}
		copies = append(copies, linkCopy{name: name, source: source})
	}
	return copies, nil
}

func (inventory *inventory) linkedFile(linkName string) (string, error) {
	current := linkName
	for range len(inventory.linkTargets) {
		current = inventory.linkTargets[current]
		kind, exists := inventory.kinds[current]
		if exists && kind == fileEntry {
			return current, nil
		}
		if !exists || kind != symlinkEntry {
			return "", unsupportedLinkError(linkName, fmt.Sprintf("%q is not a file in the archive", current))
		}
	}
	return "", unsupportedLinkError(linkName, "its targets form a loop")
}

func unsupportedLinkError(name string, problem string) error {
	return fmt.Errorf("archive symlink %q is not supported: %s", name, problem)
}
