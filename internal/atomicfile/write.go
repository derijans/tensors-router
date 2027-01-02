package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
)

func Write(path string, content []byte, mode os.FileMode) error {
	temporaryPath, err := writeTemporary(path, content, mode)
	if err != nil {
		return err
	}
	if err := replace(temporaryPath, path); err != nil {
		_ = os.Remove(temporaryPath)
		return err
	}
	return nil
}

func writeTemporary(path string, content []byte, mode os.FileMode) (string, error) {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", err
	}
	temporary, err := os.CreateTemp(directory, "."+filepath.Base(path)+"-*")
	if err != nil {
		return "", err
	}
	err = fillAndClose(temporary, content, mode)
	if err != nil {
		_ = os.Remove(temporary.Name())
		return "", err
	}
	return temporary.Name(), nil
}

func fillAndClose(file *os.File, content []byte, mode os.FileMode) error {
	err := file.Chmod(mode)
	if err == nil {
		_, err = file.Write(content)
	}
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}
