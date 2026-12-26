package backendarchive

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

var ErrChangedFile = errors.New("the archive would replace a file with different content")

type extractionRoot struct {
	root           *os.Root
	budget         *byteBudget
	strippedPrefix string

	refuseChangedFiles bool
}

func (output extractionRoot) destination(name string) (string, bool, error) {
	if output.strippedPrefix == "" {
		return name, true, nil
	}
	if name+"/" == output.strippedPrefix {
		return "", false, nil
	}
	stripped, inside := strings.CutPrefix(name, output.strippedPrefix)
	if !inside {
		return "", false, fmt.Errorf("archive entry %q is outside the top-level directory", name)
	}
	return stripped, true, nil
}

func (output extractionRoot) writeDirectory(name string) error {
	destination, needed, err := output.destination(name)
	if err != nil || !needed {
		return err
	}
	return output.ensureDirectory(destination)
}

func (output extractionRoot) writeFile(name string, content io.Reader, mode os.FileMode) error {
	destination, needed, err := output.destination(name)
	if err != nil {
		return err
	}
	if !needed {
		return fmt.Errorf("archive entry %q replaces the top-level directory", name)
	}
	if err := output.ensureDirectory(path.Dir(destination)); err != nil {
		return err
	}
	if output.refuseChangedFiles && output.exists(destination) {
		return output.requireSameContent(destination, content)
	}
	if err := output.removeReplacedFile(destination); err != nil {
		return err
	}
	file, err := output.root.OpenFile(filepath.FromSlash(destination), os.O_CREATE|os.O_RDWR|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	return finishFile(file, output.budget.meter(content), mode)
}

func (output extractionRoot) exists(name string) bool {
	_, err := output.root.Lstat(filepath.FromSlash(name))
	return err == nil
}

func (output extractionRoot) requireSameContent(name string, content io.Reader) error {
	existing, err := output.root.Open(filepath.FromSlash(name))
	if err != nil {
		return err
	}
	defer existing.Close()
	existingHash, newHash := sha256.New(), sha256.New()
	if _, err := io.Copy(existingHash, existing); err != nil {
		return err
	}
	if _, err := io.Copy(newHash, output.budget.meter(content)); err != nil {
		return err
	}
	if !bytes.Equal(existingHash.Sum(nil), newHash.Sum(nil)) {
		return fmt.Errorf("%w: %q", ErrChangedFile, name)
	}
	return nil
}

func finishFile(file *os.File, content io.Reader, mode os.FileMode) error {
	_, copyErr := io.Copy(file, content)
	if copyErr != nil {
		_ = file.Close()
		return copyErr
	}
	if err := file.Chmod(mode); err != nil {
		_ = file.Close()
		return err
	}
	syncErr := file.Sync()
	closeErr := file.Close()
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

func (output extractionRoot) copyFile(source string, name string) error {
	sourceDestination, _, err := output.destination(source)
	if err != nil {
		return err
	}
	content, err := output.root.Open(filepath.FromSlash(sourceDestination))
	if err != nil {
		return err
	}
	defer content.Close()
	info, err := content.Stat()
	if err != nil {
		return err
	}
	return output.writeFile(name, content, extractedFileMode(info.Mode()))
}

func (output extractionRoot) ensureDirectory(name string) error {
	if name == "." {
		return nil
	}
	current := ""
	for _, part := range strings.Split(name, "/") {
		current = filepath.Join(current, part)
		info, err := output.root.Lstat(current)
		if os.IsNotExist(err) {
			if err := output.root.Mkdir(current, 0o755); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("archive entry %q cannot extract through symlink %q", name, current)
		}
		if !info.IsDir() {
			return fmt.Errorf("archive entry %q conflicts with file %q", name, current)
		}
	}
	return nil
}

func (output extractionRoot) removeReplacedFile(name string) error {
	info, err := output.root.Lstat(filepath.FromSlash(name))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("archive entry %q conflicts with a directory", name)
	}
	return output.root.Remove(filepath.FromSlash(name))
}
