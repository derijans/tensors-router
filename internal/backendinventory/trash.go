package backendinventory

import (
	"errors"
	"io/fs"
	"path"
	"strings"
)

func trashed(installationID string) string {
	return path.Join(trashFolder, installationID)
}

func (folders *Folders) MoveToTrash(installation Installation) error {
	if err := folders.ensureRealDirectory(trashFolder); err != nil {
		return err
	}
	err := folders.requireRealDirectory(path.Dir(installation.Folder))
	if err == nil {
		err = folders.root.Rename(installation.Folder, trashed(installation.ID))
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (folders *Folders) RestoreFromTrash(installation Installation) error {
	return folders.root.Rename(trashed(installation.ID), installation.Folder)
}

func (folders *Folders) EmptyTrash(installationID string) error {
	return folders.root.RemoveAll(trashed(installationID))
}

func (folders *Folders) TrashedInstallations() ([]string, error) {
	return folders.entryNames(trashFolder)
}

func (folders *Folders) RemoveUnfinishedInstallation(backendID string, installationID string) error {
	names, err := folders.entryNames(backendID)
	if err != nil {
		return err
	}
	for _, name := range names {
		if strings.HasSuffix(name, "-"+installationID) {
			return folders.root.RemoveAll(path.Join(backendID, name))
		}
	}
	return nil
}
