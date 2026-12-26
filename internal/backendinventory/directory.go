package backendinventory

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

const (
	stagingFolder = ".staging"
	trashFolder   = ".trash"
	feedFolder    = ".signed-feed"
	folderMode    = 0o700
)

type Directory struct {
	path string
}

func NewDirectory(path string) Directory {
	return Directory{path: path}
}

func (directory Directory) Path() string {
	return directory.path
}

func (directory Directory) ExecutablePath(installation Installation) string {
	if !installation.Managed() {
		return installation.Executable
	}
	return filepath.Join(directory.path, filepath.FromSlash(installation.Folder), filepath.FromSlash(installation.Executable))
}

func (directory Directory) Create() (*Folders, error) {
	if err := os.MkdirAll(directory.path, folderMode); err != nil {
		return nil, fmt.Errorf("create the folder for managed backends: %w", err)
	}
	return directory.Open()
}

func (directory Directory) Open() (*Folders, error) {
	info, err := os.Lstat(directory.path)
	if err != nil {
		return nil, fmt.Errorf("open the folder for managed backends: %w", err)
	}
	if !isRealDirectory(info) {
		return nil, fmt.Errorf("the folder for managed backends must be a real directory, not a link or a file: %s", directory.path)
	}
	root, err := os.OpenRoot(directory.path)
	if err != nil {
		return nil, fmt.Errorf("open the folder for managed backends: %w", err)
	}
	opened, err := root.Stat(".")
	if err == nil && !os.SameFile(info, opened) {
		err = fmt.Errorf("the folder for managed backends was replaced while it was opened: %s", directory.path)
	}
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return &Folders{root: root, path: directory.path}, nil
}

func (directory Directory) SignedFeedCache(feedName string) (string, error) {
	folders, err := directory.Create()
	if err != nil {
		return "", err
	}
	defer folders.Close()
	if err := folders.ensureRealDirectory(feedFolder); err != nil {
		return "", err
	}
	cache := path.Join(feedFolder, feedName)
	if err := folders.ensureRealDirectory(cache); err != nil {
		return "", err
	}
	return filepath.Join(directory.path, filepath.FromSlash(cache)), nil
}

func isRealDirectory(info fs.FileInfo) bool {
	return info.Mode().Type() == fs.ModeDir
}

type Folders struct {
	root *os.Root
	path string
}

func (folders *Folders) Close() {
	_ = folders.root.Close()
}

func (folders *Folders) ensureRealDirectory(name string) error {
	if err := folders.root.Mkdir(name, folderMode); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return folders.requireRealDirectory(name)
}

func (folders *Folders) requireRealDirectory(name string) error {
	info, err := folders.root.Lstat(name)
	if err != nil {
		return err
	}
	if !isRealDirectory(info) {
		return fmt.Errorf("%w: %s", errUnexpectedEntry, name)
	}
	return nil
}

func (folders *Folders) openInstallation(folder string) (*os.Root, error) {
	for _, name := range []string{path.Dir(folder), folder} {
		if err := folders.requireRealDirectory(name); err != nil {
			return nil, err
		}
	}
	return folders.root.OpenRoot(folder)
}

func (folders *Folders) entryNames(name string) ([]string, error) {
	if err := folders.requireRealDirectory(name); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	entries, err := fs.ReadDir(folders.root.FS(), name)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for index, entry := range entries {
		names[index] = entry.Name()
	}
	return names, nil
}
