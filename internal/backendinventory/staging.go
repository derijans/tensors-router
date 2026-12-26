package backendinventory

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

const (
	stagedPayload = "payload"
	stagedTree    = "tree"
)

type Staging struct {
	folders *Folders
	name    string
}

func (folders *Folders) Stage(operationID string) (*Staging, error) {
	if err := folders.ensureRealDirectory(stagingFolder); err != nil {
		return nil, err
	}
	name := path.Join(stagingFolder, operationID)
	if err := folders.root.Mkdir(name, folderMode); err != nil {
		return nil, err
	}
	staging := &Staging{folders: folders, name: name}
	if err := folders.root.Mkdir(staging.tree(), folderMode); err != nil {
		return nil, errors.Join(err, staging.Discard())
	}
	return staging, nil
}

func (folders *Folders) ClearStaging() error {
	return folders.root.RemoveAll(stagingFolder)
}

func (staging *Staging) tree() string {
	return path.Join(staging.name, stagedTree)
}

func (staging *Staging) payload(number int) string {
	return path.Join(staging.name, stagedPayload+"-"+strconv.Itoa(number))
}

func (staging *Staging) CreatePayload(number int) (*os.File, error) {
	return staging.folders.root.OpenFile(staging.payload(number), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
}

func (staging *Staging) PayloadPath(number int) string {
	return filepath.Join(staging.folders.path, filepath.FromSlash(staging.payload(number)))
}

func (staging *Staging) UsePayloadAsProgram(number int, executable string) error {
	return staging.folders.root.Rename(staging.payload(number), path.Join(staging.tree(), executable))
}

func (staging *Staging) OpenTree() (*os.Root, error) {
	return staging.folders.root.OpenRoot(staging.tree())
}

func (staging *Staging) Discard() error {
	return staging.folders.root.RemoveAll(staging.name)
}

func (staging *Staging) MoveInto(ctx context.Context, folder string) error {
	folders := staging.folders
	if err := folders.ensureRealDirectory(path.Dir(folder)); err != nil {
		return err
	}
	if _, err := folders.root.Lstat(folder); !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(fmt.Errorf("the backend folder %s exists already", folder), err)
	}
	return folders.renameOnceReleased(ctx, staging.tree(), folder)
}

const (
	releaseAttempts = 20
	releaseWait     = 250 * time.Millisecond
)

func (folders *Folders) renameOnceReleased(ctx context.Context, from string, to string) error {
	for attempt := 1; ; attempt++ {
		err := folders.root.Rename(from, to)
		if err == nil || attempt == releaseAttempts || !mayBeHeldByAScanner(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-time.After(releaseWait):
		}
	}
}

func mayBeHeldByAScanner(err error) bool {
	return runtime.GOOS == "windows" && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrExist)
}
