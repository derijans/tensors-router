package downloader

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type CompleteSnapshot struct {
	Folder     string `json:"folder"`
	TreeSHA256 string `json:"tree_sha256"`
}

func (manager *Manager) CompleteSnapshot(ctx context.Context, request RepositoryRequest) (CompleteSnapshot, bool, error) {
	folder, err := snapshotDirectoryResolve(manager.config.Storage.Root, request.Repository, request.Revision)
	if err != nil {
		return CompleteSnapshot{}, false, err
	}
	present, err := regularFileCount(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return CompleteSnapshot{}, false, nil
	}
	if err != nil {
		return CompleteSnapshot{}, false, err
	}
	details, err := manager.hub.Repository(ctx, request.Repository, request.Revision, manager.token(request.Token))
	if err != nil {
		return CompleteSnapshot{}, false, err
	}
	if present != len(details.Files) || len(details.Skipped) > 0 || details.Commit != request.Revision {
		return CompleteSnapshot{}, false, nil
	}
	files := make([]JobFile, 0, len(details.Files))
	for _, file := range details.Files {
		if complete, err := matchesRepositoryFile(ctx, folder, file); err != nil || !complete {
			return CompleteSnapshot{}, false, err
		}
		files = append(files, JobFile{Path: file.Path, Size: file.Size})
	}
	digest, err := computeDownloadedSnapshotDigest(manager.config.Storage.Root, request.Repository, request.Revision, files)
	if err != nil {
		return CompleteSnapshot{}, false, err
	}
	return CompleteSnapshot{Folder: folder, TreeSHA256: digest}, true, nil
}

func regularFileCount(folder string) (int, error) {
	count := 0
	err := filepath.WalkDir(folder, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			count++
		}
		return err
	})
	return count, err
}

func matchesRepositoryFile(ctx context.Context, folder string, file File) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	location := filepath.Join(folder, filepath.FromSlash(file.Path))
	info, err := os.Lstat(location)
	if err != nil || !info.Mode().IsRegular() || info.Size() != file.Size {
		return false, nil
	}
	digests, err := hashStagedFile(location, file.Size)
	if err != nil {
		return false, err
	}
	if validSHA256(strings.TrimPrefix(file.LFSHash, "sha256:")) || validGitObjectID(strings.ToLower(file.GitOID)) {
		planned := JobFile{Path: file.Path, Size: file.Size, ExpectedSHA256: file.LFSHash, ExpectedGitOID: file.GitOID}
		return verifyStagedFile(planned, digests) == nil, nil
	}
	return false, nil
}
