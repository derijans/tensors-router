package vllmmodelfiles

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"tensors-router/internal/vllm"
)

const (
	folderName     = "model-files"
	draftsName     = ".drafts"
	draftLifetime  = 24 * time.Hour
	draftIDBytes   = 16
	fileMode       = 0o600
	folderMode     = 0o700
	partialSuffix  = ".partial"
	jsonFileSuffix = ".json"
)

var (
	ErrUnknownDraft = errors.New("the config and tokenizer files are not there any more; choose them again")

	draftIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

type Store struct {
	root   *os.Root
	folder string
}

func OpenStore(dataDir string) (*Store, error) {
	folder, err := filepath.Abs(filepath.Join(dataDir, folderName))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(folder, draftsName), folderMode); err != nil {
		return nil, fmt.Errorf("create the folder for config and tokenizer files: %w", err)
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, fmt.Errorf("open the folder for config and tokenizer files: %w", err)
	}
	return &Store{root: root, folder: folder}, nil
}

func (store *Store) Close() error {
	return store.root.Close()
}

func (store *Store) Folder() string {
	return store.folder
}

func (store *Store) RemoveExpiredDrafts(now time.Time) error {
	return store.removeDrafts(func(entry fs.DirEntry) bool {
		info, err := entry.Info()
		return err == nil && now.Sub(info.ModTime()) >= draftLifetime
	})
}

func (store *Store) RemoveAllDrafts() error {
	return store.removeDrafts(func(fs.DirEntry) bool { return true })
}

func (store *Store) removeDrafts(unwanted func(fs.DirEntry) bool) error {
	entries, err := fs.ReadDir(store.root.FS(), draftsName)
	if err != nil {
		return err
	}
	var problems []error
	for _, entry := range entries {
		if unwanted(entry) {
			problems = append(problems, store.root.RemoveAll(draftPath(entry.Name())))
		}
	}
	return errors.Join(problems...)
}

func (store *Store) NewDraft() (*Draft, error) {
	random := make([]byte, draftIDBytes)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	id := hex.EncodeToString(random)
	if err := store.root.Mkdir(draftPath(id), folderMode); err != nil {
		return nil, err
	}
	return &Draft{ID: id, store: store}, nil
}

func (store *Store) Draft(id string) (*Draft, error) {
	if !draftIDPattern.MatchString(id) {
		return nil, ErrUnknownDraft
	}
	if info, err := store.root.Lstat(draftPath(id)); err != nil || !info.IsDir() {
		return nil, ErrUnknownDraft
	}
	return &Draft{ID: id, store: store}, nil
}

func draftPath(id string) string {
	return draftsName + "/" + id
}

type Draft struct {
	ID    string
	store *Store
}

type File struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

func (draft *Draft) Folder() string {
	return filepath.Join(draft.store.folder, draftsName, draft.ID)
}

func (draft *Draft) Files() ([]File, error) {
	entries, err := fs.ReadDir(draft.store.root.FS(), draftPath(draft.ID))
	if err != nil {
		return nil, ErrUnknownDraft
	}
	files := make([]File, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || !IsAccepted(entry.Name()) {
			continue
		}
		files = append(files, File{Name: entry.Name(), Size: info.Size()})
	}
	return files, nil
}

func (draft *Draft) Names() ([]string, error) {
	files, err := draft.Files()
	names := make([]string, 0, len(files))
	for _, file := range files {
		names = append(names, file.Name)
	}
	return names, err
}

func (draft *Draft) Add(name string, content io.Reader) error {
	if err := acceptName(name); err != nil {
		return err
	}
	occupied, err := draft.sizeWithout(name)
	if err != nil {
		return err
	}
	if err := ignoreMissing(draft.store.root.Remove(draftPath(draft.ID) + "/" + originName)); err != nil {
		return err
	}
	destination := draftPath(draft.ID) + "/" + name
	partial := destination + partialSuffix
	if err := draft.writePartial(partial, name, io.LimitReader(content, MaximumFileBytes+1), occupied); err != nil {
		return errors.Join(err, ignoreMissing(draft.store.root.Remove(partial)))
	}
	return draft.store.root.Rename(partial, destination)
}

func (draft *Draft) sizeWithout(name string) (int64, error) {
	files, err := draft.Files()
	if err != nil {
		return 0, err
	}
	var total int64
	for _, file := range files {
		if file.Name != name {
			total += file.Size
		}
	}
	return total, nil
}

func (draft *Draft) writePartial(partial string, name string, content io.Reader, occupied int64) error {
	file, err := draft.store.root.OpenFile(partial, os.O_CREATE|os.O_TRUNC|os.O_RDWR, fileMode)
	if err != nil {
		return err
	}
	defer file.Close()
	written, err := io.Copy(file, content)
	switch {
	case err != nil:
		return err
	case written == 0:
		return RefusedFileError{Name: name, Reason: "the file is empty"}
	case written > MaximumFileBytes:
		return RefusedFileError{Name: name, Reason: fmt.Sprintf("a file must not be larger than %d MiB", MaximumFileBytes>>20)}
	case occupied+written > MaximumSetBytes:
		return RefusedFileError{Name: name, Reason: fmt.Sprintf("all files together must not be larger than %d MiB", MaximumSetBytes>>20)}
	}
	if strings.HasSuffix(name, jsonFileSuffix) {
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return err
		}
		if !isOneJSONValue(file) {
			return RefusedFileError{Name: name, Reason: "the file is not valid JSON"}
		}
	}
	return file.Sync()
}

func isOneJSONValue(content io.Reader) bool {
	decoder := json.NewDecoder(content)
	var value json.RawMessage
	if decoder.Decode(&value) != nil {
		return false
	}
	return errors.Is(decoder.Decode(&value), io.EOF)
}

func (draft *Draft) Facts() (Facts, error) {
	names, err := draft.Names()
	if err != nil {
		return Facts{}, err
	}
	files, err := fs.Sub(draft.store.root.FS(), draftPath(draft.ID))
	if err != nil {
		return Facts{}, err
	}
	return ReadFacts(files, names)
}

func (draft *Draft) MissingParts() ([]string, error) {
	names, err := draft.Names()
	if err != nil {
		return nil, err
	}
	return MissingParts(names), nil
}

func (draft *Draft) Keep() (vllm.SnapshotIdentity, error) {
	if missing, err := draft.MissingParts(); err != nil {
		return vllm.SnapshotIdentity{}, err
	} else if len(missing) > 0 {
		return vllm.SnapshotIdentity{}, fmt.Errorf("these files are missing: %s", strings.Join(missing, ", "))
	}
	origin := draft.Origin()
	if err := draft.removeUnfinishedFiles(); err != nil {
		return vllm.SnapshotIdentity{}, err
	}
	if total, err := draft.sizeWithout(""); err != nil || total > MaximumSetBytes {
		return vllm.SnapshotIdentity{}, errors.Join(err, fmt.Errorf("all files together must not be larger than %d MiB", MaximumSetBytes>>20))
	}
	digest, err := vllm.ComputeSnapshotDigest(draft.Folder())
	if err != nil {
		return vllm.SnapshotIdentity{}, err
	}
	identity := vllm.SnapshotIdentity{Repository: origin.Repository, Revision: origin.Commit, Path: filepath.Join(draft.store.folder, digest.TreeSHA256), TreeDigest: digest.TreeSHA256}
	if _, err := draft.store.root.Lstat(digest.TreeSHA256); err == nil {
		if err := vllm.VerifySnapshot(identity); err != nil {
			return vllm.SnapshotIdentity{}, fmt.Errorf("the folder %s was changed after it was written: %w", identity.Path, err)
		}
		return identity, draft.Discard()
	}
	return identity, draft.store.root.Rename(draftPath(draft.ID), digest.TreeSHA256)
}

func (draft *Draft) removeUnfinishedFiles() error {
	entries, err := fs.ReadDir(draft.store.root.FS(), draftPath(draft.ID))
	if err != nil {
		return ErrUnknownDraft
	}
	var problems []error
	for _, entry := range entries {
		if !IsAccepted(entry.Name()) {
			problems = append(problems, draft.store.root.RemoveAll(draftPath(draft.ID)+"/"+entry.Name()))
		}
	}
	return errors.Join(problems...)
}

func (draft *Draft) Discard() error {
	return draft.store.root.RemoveAll(draftPath(draft.ID))
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

const originName = ".origin"

type Origin struct {
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
}

func (draft *Draft) RememberOrigin(origin Origin) error {
	content, err := json.Marshal(origin)
	if err != nil {
		return err
	}
	return draft.store.root.WriteFile(draftPath(draft.ID)+"/"+originName, content, fileMode)
}

func (draft *Draft) Origin() Origin {
	var origin Origin
	content, err := draft.store.root.ReadFile(draftPath(draft.ID) + "/" + originName)
	if err != nil || json.Unmarshal(content, &origin) != nil {
		return Origin{}
	}
	return origin
}
