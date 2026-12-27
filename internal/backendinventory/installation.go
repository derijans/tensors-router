package backendinventory

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"strings"
	"time"
)

type FileState string

const (
	FilesReady    FileState = "ready"
	FilesChanged  FileState = "changed"
	FilesMissing  FileState = "missing"
	FilesDeleting FileState = "deleting"
	FilesDeleted  FileState = "files_deleted"
)

type Installation struct {
	ID        string
	BackendID string
	Provenance
	Payloads           []Payload
	TreeSHA256         string
	SizeBytes          int64
	Folder             string
	Executable         string
	FileState          FileState
	FileStateChangedAt time.Time
	InstalledAt        time.Time
}

func (installation Installation) Managed() bool {
	return installation.Origin != OriginExisting
}

func (installation Installation) Name() string {
	switch {
	case installation.Version != "":
		return installation.Version
	case installation.Build != "":
		return installation.Build
	default:
		return installation.ID
	}
}

func (installation Installation) CameFromSameProgramAs(files []Payload) bool {
	if len(installation.Payloads) == 0 || len(files) == 0 {
		return false
	}
	return files[0].SHA256 != "" && strings.EqualFold(installation.Payloads[0].SHA256, files[0].SHA256)
}

func (installation Installation) HasFiles() bool {
	return installation.FileState != FilesDeleting && installation.FileState != FilesDeleted
}

const installationIDBytes = 4

var installationIDPattern = regexp.MustCompile(`^[0-9a-f]{8}$`)

func NewInstallationID() string {
	random := make([]byte, installationIDBytes)
	_, _ = rand.Read(random)
	return hex.EncodeToString(random)
}

func ValidInstallationID(id string) bool {
	return installationIDPattern.MatchString(id)
}
