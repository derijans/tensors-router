package downloader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

type FileFetchRequest struct {
	Repository       string   `json:"repository"`
	Commit           string   `json:"commit"`
	Names            []string `json:"names"`
	Folder           string   `json:"folder"`
	MaximumFileBytes int64    `json:"maximum_file_bytes"`
	MaximumSetBytes  int64    `json:"maximum_set_bytes"`
	Token            string   `json:"token,omitempty"`
}

func (manager *Manager) FetchFiles(ctx context.Context, request FileFetchRequest) ([]File, error) {
	if !validGitObjectID(request.Commit) {
		return nil, fmt.Errorf("files are only fetched from an exact commit")
	}
	if err := requirePlainFolder(request.Folder); err != nil {
		return nil, err
	}
	token := manager.token(request.Token)
	details, err := manager.hub.Repository(ctx, request.Repository, request.Commit, token)
	if err != nil {
		return nil, err
	}
	files := slices.DeleteFunc(details.Files, func(file File) bool { return !slices.Contains(request.Names, file.Path) })
	if err := request.refuseLargeFiles(files); err != nil {
		return nil, err
	}
	for _, file := range files {
		if err := manager.fetchFile(ctx, request, details.Commit, file, token); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func requirePlainFolder(folder string) error {
	info, err := os.Lstat(folder)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(folder) || !info.IsDir() {
		return fmt.Errorf("%q is not a folder", folder)
	}
	return nil
}

func (request FileFetchRequest) refuseLargeFiles(files []File) error {
	var total int64
	for _, file := range files {
		if file.Size < 0 || file.Size > request.MaximumFileBytes {
			return fmt.Errorf("%q is larger than %s", file.Path, formatBytes(request.MaximumFileBytes))
		}
		total += file.Size
	}
	if total > request.MaximumSetBytes {
		return fmt.Errorf("the files are larger than %s together", formatBytes(request.MaximumSetBytes))
	}
	return nil
}

func (manager *Manager) fetchFile(ctx context.Context, request FileFetchRequest, commit string, file File, token string) error {
	destination := filepath.Join(request.Folder, file.Path)
	digests, err := manager.downloadFile(ctx, fileDownload{
		repository:     request.Repository,
		commit:         commit,
		repositoryPath: file.Path,
		stagingPath:    destination,
		expectedSize:   file.Size,
		token:          token,
	})
	if err != nil {
		return err
	}
	planned := JobFile{Path: file.Path, Size: file.Size, ExpectedSHA256: file.LFSHash, ExpectedGitOID: file.GitOID}
	if err := verifyStagedFile(planned, digests); err != nil {
		_ = os.Remove(destination)
		return err
	}
	return nil
}
