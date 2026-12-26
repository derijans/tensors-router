package update

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"tensors-router/internal/backendarchive"
)

func archiveInstallDir(target downloadTarget, archiveBinaryPath string) (string, error) {
	targetPath := filepath.ToSlash(filepath.Clean(target.BinaryPath))
	archivePath := filepath.ToSlash(filepath.Clean(archiveBinaryPath))
	if installDir, trimmed := trimInstallPathSuffix(targetPath, "/"+archivePath); trimmed {
		if installDir == "" || installDir == "." {
			return "", fmt.Errorf("%s binary_path must include a backend install directory", target.Name)
		}
		return filepath.FromSlash(installDir), nil
	}
	installDir := filepath.Dir(target.BinaryPath)
	if installDir == "." || installDir == "" {
		return "", fmt.Errorf("%s binary_path must include a backend install directory", target.Name)
	}
	return installDir, nil
}

func targetPathCanContainArchivePath(targetPath string, archivePath string) bool {
	cleanTargetPath := filepath.ToSlash(filepath.Clean(targetPath))
	cleanArchivePath := filepath.ToSlash(filepath.Clean(archivePath))
	_, hasArchiveSuffix := trimInstallPathSuffix(cleanTargetPath, "/"+cleanArchivePath)
	return sameInstallPath(cleanTargetPath, cleanArchivePath) || hasArchiveSuffix
}

func matchesBinaryArchiveName(entryName string, names []string) bool {
	for _, name := range names {
		if sameInstallPath(entryName, name) {
			return true
		}
	}
	return false
}

func removeInstallDir(path string) error {
	cleanPath := filepath.Clean(path)
	if cleanPath == "." || cleanPath == "" {
		return fmt.Errorf("refusing to remove install directory %q", path)
	}
	absolutePath, err := filepath.Abs(cleanPath)
	if err != nil {
		return err
	}
	if filepath.Dir(absolutePath) == absolutePath {
		return fmt.Errorf("refusing to remove install directory %q", path)
	}
	return os.RemoveAll(cleanPath)
}

func binaryArchiveNames(target downloadTarget) []string {
	values := make([]string, 0, 4)
	for _, candidate := range []string{target.BinaryPath, target.Name} {
		value := strings.TrimSpace(filepath.Base(candidate))
		if value == "" || containsFold(values, value) {
			continue
		}
		values = append(values, value)
		if filepath.Ext(value) == "" && !containsFold(values, value+".exe") {
			values = append(values, value+".exe")
		}
	}
	return values
}

func containsFold(values []string, candidate string) bool {
	for _, value := range values {
		if strings.EqualFold(value, candidate) {
			return true
		}
	}
	return false
}

type installLayout struct {
	installDir             string
	binaryPath             string
	stripTopLevelDirectory bool
}

func planInstallLayout(archive *backendarchive.Archive, target downloadTarget) (installLayout, error) {
	archivedBinaryPath, err := findArchivedBinary(archive, target)
	if err != nil {
		return installLayout{}, err
	}
	installDir, err := archiveInstallDir(target, archivedBinaryPath)
	if err != nil {
		return installLayout{}, err
	}
	layout := installLayout{installDir: installDir, binaryPath: archivedBinaryPath}
	if targetPathCanContainArchivePath(target.BinaryPath, archivedBinaryPath) || path.Dir(archivedBinaryPath) == "." {
		return layout, nil
	}
	topLevelDirectory, exists := archive.TopLevelDirectory()
	if !exists {
		return installLayout{}, fmt.Errorf("%s archive cannot normalize its versioned top-level directory", target.Name)
	}
	layout.stripTopLevelDirectory = true
	layout.binaryPath = strings.TrimPrefix(archivedBinaryPath, topLevelDirectory+"/")
	return layout, nil
}

func findArchivedBinary(archive *backendarchive.Archive, target downloadTarget) (string, error) {
	binaryNames := binaryArchiveNames(target)
	archivedBinaryPath, found := archive.FindExecutable(backendarchive.ExecutableSearch{
		MatchesFileName: func(fileName string) bool { return matchesBinaryArchiveName(fileName, binaryNames) },
		IsPreferredPath: func(archivePath string) bool { return targetPathCanContainArchivePath(target.BinaryPath, archivePath) },
	})
	if !found {
		return "", fmt.Errorf("%s archive does not contain %s", target.Name, strings.Join(binaryNames, " or "))
	}
	return archivedBinaryPath, nil
}
