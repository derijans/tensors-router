package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const defaultManagementDirName = "backends"

func resolveManagementDir(cfg *Config, configPath string) error {
	configured := strings.TrimSpace(cfg.Backend.ManagementDir)
	cfg.Backend.managementDirConfigured = configured != ""
	switch {
	case configured == "":
		configured = filepath.Join(cfg.Cluster.StoreDir, defaultManagementDirName)
	case !filepath.IsAbs(configured):
		configured = filepath.Join(filepath.Dir(configPath), configured)
	}
	absolute, err := filepath.Abs(configured)
	if err != nil {
		return fmt.Errorf("backend.management_dir is invalid: %w", err)
	}
	cfg.Backend.ManagementDir = absolute
	return nil
}

func validateConfiguredManagementDir(cfg *Config) error {
	if cfg.Backend.ForceDisableBackendManagement || !cfg.Backend.managementDirConfigured {
		return nil
	}
	return validateManagementDir(cfg)
}

func validateManagementDir(cfg *Config) error {
	managementDir := cfg.Backend.ManagementDir
	if filepath.Dir(managementDir) == managementDir {
		return fmt.Errorf("backend.management_dir must not be the root of a drive: %s", managementDir)
	}
	info, err := os.Lstat(managementDir)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("backend.management_dir cannot be inspected: %w", err)
	}
	if err == nil && info.Mode().Type() != os.ModeDir {
		return fmt.Errorf("backend.management_dir must be a real directory, not a link or a file: %s", managementDir)
	}
	inside, err := directoryContains(cfg.Models.ConfigDir, managementDir)
	if err != nil {
		return fmt.Errorf("backend.management_dir cannot be compared with models.config_dir: %w", err)
	}
	if inside {
		return fmt.Errorf("backend.management_dir must not be inside models.config_dir: %s", managementDir)
	}
	return nil
}

func directoryContains(parent string, candidate string) (bool, error) {
	return directoryContainsBy(os.SameFile, parent, candidate)
}

type fileComparison func(os.FileInfo, os.FileInfo) bool

func directoryContainsBy(sameFile fileComparison, parent string, candidate string) (bool, error) {
	resolvedParent, err := resolveExistingLinks(parent)
	if err != nil {
		return false, err
	}
	resolvedCandidate, err := resolveExistingLinks(candidate)
	if err != nil {
		return false, err
	}
	relative, err := filepath.Rel(resolvedParent, resolvedCandidate)
	if err == nil && filepath.IsLocal(relative) {
		return true, nil
	}
	return sameFile.findsAncestor(resolvedCandidate, resolvedParent)
}

func (sameFile fileComparison) findsAncestor(path string, ancestor string) (bool, error) {
	ancestorInfo, err := os.Stat(ancestor)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !sameFile.tellsFromParent(ancestor, ancestorInfo) {
		return false, nil
	}
	for {
		info, err := os.Stat(path)
		if err != nil && !os.IsNotExist(err) {
			return false, err
		}
		if err == nil && sameFile(info, ancestorInfo) {
			return true, nil
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false, nil
		}
		path = parent
	}
}

func (sameFile fileComparison) tellsFromParent(directory string, info os.FileInfo) bool {
	parent := filepath.Dir(directory)
	if parent == directory {
		return true
	}
	parentInfo, err := os.Stat(parent)
	return err != nil || !sameFile(info, parentInfo)
}

func resolveExistingLinks(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	existing, missing := absolute, ""
	for {
		resolved, err := filepath.EvalSymlinks(existing)
		if err == nil {
			return filepath.Join(resolved, missing), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(existing) == existing {
			return absolute, nil
		}
		missing = filepath.Join(filepath.Base(existing), missing)
		existing = filepath.Dir(existing)
	}
}
