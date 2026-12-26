package update

import (
	"path/filepath"
	"strings"
)

type RecordedRelease struct {
	ID  string
	Tag string
	URL string
}

func metadataFileName(backendID string) string {
	return backendID + "-update.json"
}

func ReleaseOfInstalledBinary(dataDir string, backendID string, binarySHA256 string) (RecordedRelease, bool) {
	recorded := readMetadataFile(filepath.Join(dataDir, metadataFileName(backendID)))
	if binarySHA256 == "" || !strings.EqualFold(recorded.BinarySHA256, binarySHA256) {
		return RecordedRelease{}, false
	}
	return RecordedRelease{ID: recorded.ReleaseID, Tag: recorded.ReleaseTag, URL: recorded.URL}, true
}
