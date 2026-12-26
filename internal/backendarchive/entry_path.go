package backendarchive

import (
	"fmt"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

func cleanEntryPath(entryName string, maximumLength int) (string, error) {
	cleanName := path.Clean(strings.ReplaceAll(entryName, "\\", "/"))
	if strings.Contains(entryName, "..") || strings.HasPrefix(cleanName, "/") {
		return "", unsafeEntryError(entryName, "it leaves the archive")
	}
	if utf8.RuneCountInString(cleanName) > maximumLength {
		return "", fmt.Errorf("%w: archive entry path is longer than %d characters", ErrLimitExceeded, maximumLength)
	}
	if cleanName == "." {
		return cleanName, nil
	}
	for _, part := range strings.Split(cleanName, "/") {
		if problem := unsafeNameProblem(part); problem != "" {
			return "", unsafeEntryError(entryName, problem)
		}
	}
	return cleanName, nil
}

func unsafeEntryError(entryName string, problem string) error {
	return fmt.Errorf("archive entry %q is not a safe relative path: %s", entryName, problem)
}

func unsafeNameProblem(name string) string {
	switch {
	case name == "":
		return "it has an empty name"
	case !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl):
		return "it contains unreadable characters"
	case strings.Contains(name, ":"):
		return "it names a drive or an alternate data stream"
	case strings.HasSuffix(name, ".") || strings.HasSuffix(name, " "):
		return "it ends in a dot or space"
	case isWindowsDeviceName(name):
		return "it is a reserved Windows device name"
	default:
		return ""
	}
}

func isWindowsDeviceName(name string) bool {
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.ToUpper(strings.TrimRight(stem, " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	port, isSerial := strings.CutPrefix(stem, "COM")
	if !isSerial {
		var isParallel bool
		if port, isParallel = strings.CutPrefix(stem, "LPT"); !isParallel {
			return false
		}
	}
	return utf8.RuneCountInString(port) == 1 && strings.Contains("0123456789¹²³", port)
}

func caseInsensitiveKey(name string) string {
	return strings.ToLower(strings.ToUpper(name))
}
