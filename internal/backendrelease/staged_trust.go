package backendrelease

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"tensors-router/internal/atomicfile"
)

const stagingPattern = ".refresh-*"

type StagedTrust struct {
	CurrentDir string
	StagingDir string
}

func stageTrust(cacheDir string) (*StagedTrust, error) {
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return nil, err
	}
	stagingDir, err := os.MkdirTemp(cacheDir, stagingPattern)
	if err != nil {
		return nil, err
	}
	trust := &StagedTrust{CurrentDir: filepath.Join(cacheDir, "current"), StagingDir: stagingDir}
	if err := copyTrustedCache(filepath.Join(trust.CurrentDir, "metadata"), filepath.Join(stagingDir, "metadata")); err != nil {
		trust.Discard()
		return nil, err
	}
	return trust, nil
}

func newestKnownRoot(metadataDir string, trustedRoot []byte) ([]byte, error) {
	cachedRoot, err := os.ReadFile(filepath.Join(metadataDir, "root.json"))
	if os.IsNotExist(err) {
		return trustedRoot, nil
	}
	return cachedRoot, err
}

func copyTrustedCache(source string, destination string) error {
	if err := os.MkdirAll(destination, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("trusted metadata cache contains unsupported entry %s", entry.Name())
		}
		content, err := os.ReadFile(filepath.Join(source, entry.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(destination, entry.Name()), content, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func (trust *StagedTrust) Discard() {
	if trust != nil && trust.StagingDir != "" {
		_ = os.RemoveAll(trust.StagingDir)
	}
}

func (trust *StagedTrust) Keep() error {
	source := filepath.Join(trust.StagingDir, "metadata")
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(source, entry.Name()))
		if err != nil {
			return err
		}
		if err := atomicfile.Write(filepath.Join(trust.CurrentDir, "metadata", entry.Name()), content, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func removeAbandonedStaging(cacheDir string) error {
	abandoned, err := filepath.Glob(filepath.Join(cacheDir, stagingPattern))
	if err != nil {
		return err
	}
	var failures []error
	for _, stagingDir := range abandoned {
		failures = append(failures, os.RemoveAll(stagingDir))
	}
	return errors.Join(failures...)
}
