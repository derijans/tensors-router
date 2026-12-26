package backendinventory

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
)

func (directory Directory) CheckFiles(ctx context.Context, installation Installation) (FileState, error) {
	if !installation.HasFiles() {
		return installation.FileState, nil
	}
	unchanged, err := directory.filesAreUnchanged(ctx, installation)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return FilesMissing, nil
	case errors.Is(err, errUnexpectedEntry):
		return FilesChanged, nil
	case err != nil:
		return "", err
	case unchanged:
		return FilesReady, nil
	default:
		return FilesChanged, nil
	}
}

func (directory Directory) filesAreUnchanged(ctx context.Context, installation Installation) (bool, error) {
	if !installation.Managed() {
		digest, _, err := DigestFile(ctx, installation.Executable)
		return len(installation.Payloads) == 1 && digest == installation.Payloads[0].SHA256, err
	}
	folders, err := directory.Open()
	if err != nil {
		return false, err
	}
	defer folders.Close()
	root, err := folders.openInstallation(installation.Folder)
	if err != nil {
		return false, err
	}
	defer root.Close()
	tree, err := DigestTree(ctx, root)
	return tree.SHA256 == installation.TreeSHA256, err
}

func (directory Directory) FilesExist(installation Installation) (bool, error) {
	folders, err := directory.Open()
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer folders.Close()
	_, err = folders.root.Lstat(path.Join(installation.Folder, filepath.ToSlash(installation.Executable)))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
