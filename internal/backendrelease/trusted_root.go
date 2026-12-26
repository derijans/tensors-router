package backendrelease

import (
	_ "embed"
	"fmt"
	"os"
	"strings"
)

//go:embed trusted-root.json
var embeddedTrustedRoot string

func TrustedRoot() []byte {
	return []byte(embeddedTrustedRoot)
}

func ReadTrustedRoot(rootPath string) ([]byte, error) {
	rootPath = strings.TrimSpace(rootPath)
	if rootPath == "" {
		return TrustedRoot(), nil
	}
	content, err := os.ReadFile(rootPath)
	if err != nil {
		return nil, fmt.Errorf("read updates.tuf_root_path: %w", err)
	}
	return content, nil
}
