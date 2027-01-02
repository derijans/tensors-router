package atomicfile

import (
	"errors"
	"io/fs"
	"os"
)

func Create(path string, content []byte, mode os.FileMode) error {
	temporaryPath, err := writeTemporary(path, content, mode)
	if err != nil {
		return err
	}
	defer os.Remove(temporaryPath)
	err = os.Link(temporaryPath, path)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return err
	}
	return createWithoutLink(path, content, mode)
}

func createWithoutLink(path string, content []byte, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if err := fillAndClose(file, content, mode); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
