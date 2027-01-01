package vllm

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func pointInterpreterAtFinalPath(stagePath string, finalPath string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	if err := retargetStagedLinks(filepath.Join(stagePath, "bin"), stagePath, finalPath); err != nil {
		return err
	}
	return replaceStagePathInFile(filepath.Join(stagePath, "pyvenv.cfg"), stagePath, finalPath)
}

func retargetStagedLinks(directory string, stagePath string, finalPath string) error {
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		linkPath := filepath.Join(directory, entry.Name())
		target, err := os.Readlink(linkPath)
		if err != nil {
			return err
		}
		staged, found := strings.CutPrefix(target, stagePath+string(filepath.Separator))
		if !found {
			continue
		}
		if err := os.Remove(linkPath); err != nil {
			return err
		}
		if err := os.Symlink(filepath.Join(finalPath, staged), linkPath); err != nil {
			return err
		}
	}
	return nil
}

func replaceStagePathInFile(path string, stagePath string, finalPath string) error {
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	relocated := strings.ReplaceAll(string(content), stagePath, finalPath)
	if relocated == string(content) {
		return nil
	}
	return os.WriteFile(path, []byte(relocated), 0o600)
}

func interpreterExists(environmentPath string) bool {
	info, err := os.Stat(environmentPythonPath(environmentPath))
	return err == nil && info.Mode().IsRegular()
}
