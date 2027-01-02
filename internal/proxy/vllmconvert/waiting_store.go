package vllmconvert

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tensors-router/internal/atomicfile"
)

const waitingFileExtension = ".json"

type waitingConversion struct {
	ID            string                     `json:"id"`
	Name          string                     `json:"name"`
	Source        string                     `json:"source"`
	Repository    string                     `json:"repository"`
	Commit        string                     `json:"commit"`
	TotalBytes    int64                      `json:"total_bytes"`
	ConfirmUnsafe bool                       `json:"confirm_unsafe,omitempty"`
	JobID         string                     `json:"job_id,omitempty"`
	Config        map[string]json.RawMessage `json:"config"`
	CreatedAt     time.Time                  `json:"created_at"`
}

type waitingFolder struct {
	path string
}

func (folder waitingFolder) save(conversion waitingConversion) error {
	if err := os.MkdirAll(folder.path, 0o700); err != nil {
		return err
	}
	content, err := json.MarshalIndent(conversion, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(folder.fileOf(conversion.ID), content, 0o600)
}

func (folder waitingFolder) remove(id string) error {
	err := os.Remove(folder.fileOf(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (folder waitingFolder) load() ([]waitingConversion, error) {
	entries, err := os.ReadDir(folder.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var conversions []waitingConversion
	var problems []error
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != waitingFileExtension {
			continue
		}
		content, err := os.ReadFile(filepath.Join(folder.path, entry.Name()))
		var conversion waitingConversion
		if err == nil {
			err = json.Unmarshal(content, &conversion)
		}
		if err == nil && conversion.ID != strings.TrimSuffix(entry.Name(), waitingFileExtension) {
			err = errors.New("the waiting conversion " + entry.Name() + " does not match its file name")
		}
		if err != nil {
			problems = append(problems, err)
			continue
		}
		conversions = append(conversions, conversion)
	}
	return conversions, errors.Join(problems...)
}

func (folder waitingFolder) fileOf(id string) string {
	return filepath.Join(folder.path, id+waitingFileExtension)
}
