package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"tensors-router/internal/atomicfile"
)

type metadata struct {
	CheckedAt    time.Time         `json:"checked_at"`
	ETag         string            `json:"etag,omitempty"`
	LastModified string            `json:"last_modified,omitempty"`
	URL          string            `json:"url"`
	SHA256       string            `json:"sha256"`
	BinarySHA256 string            `json:"binary_sha256,omitempty"`
	ReleaseID    string            `json:"release_id,omitempty"`
	ReleaseTag   string            `json:"release_tag,omitempty"`
	Payloads     []payloadMetadata `json:"payloads,omitempty"`
}

type payloadMetadata struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

func (manager *Manager) readMetadata(target downloadTarget) metadata {
	return readMetadataFile(manager.metadataPath(target))
}

func readMetadataFile(path string) metadata {
	content, err := os.ReadFile(path)
	if err != nil {
		return metadata{}
	}
	var value metadata
	if err := json.Unmarshal(content, &value); err != nil {
		return metadata{}
	}
	return value
}

func (manager *Manager) writeMetadata(target downloadTarget, value metadata) error {
	if err := os.MkdirAll(target.DataDir, 0o755); err != nil {
		return err
	}
	content, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(manager.metadataPath(target), content, 0o644)
}

func (manager *Manager) metadataPath(target downloadTarget) string {
	return filepath.Join(target.DataDir, target.MetadataName)
}
