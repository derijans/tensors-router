package backendinventory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"tensors-router/internal/backendrelease"
)

type ReleaseList struct {
	RepositoryURL string
	ETag          string
	FetchedAt     time.Time
	Releases      []backendrelease.Release
}

func (records Records) ReleaseList(ctx context.Context, repositoryURL string) (ReleaseList, error) {
	list := ReleaseList{RepositoryURL: repositoryURL}
	var fetchedAt int64
	var releases string
	err := records.database.QueryRowContext(ctx, `SELECT etag, fetched_at, releases FROM backend_release_lists WHERE repository = ?`, repositoryKey(repositoryURL)).
		Scan(&list.ETag, &fetchedAt, &releases)
	if errors.Is(err, sql.ErrNoRows) {
		return list, nil
	}
	if err != nil {
		return ReleaseList{}, err
	}
	if err := json.Unmarshal([]byte(releases), &list.Releases); err != nil {
		return ReleaseList{RepositoryURL: repositoryURL}, nil
	}
	list.FetchedAt = loadedTime(fetchedAt)
	return list, nil
}

func (records Records) PutReleaseList(ctx context.Context, list ReleaseList) error {
	releases, err := json.Marshal(list.Releases)
	if err != nil {
		return err
	}
	_, err = records.database.ExecContext(ctx, `INSERT INTO backend_release_lists (repository, etag, fetched_at, releases) VALUES (?, ?, ?, ?)
		ON CONFLICT(repository) DO UPDATE SET etag = excluded.etag, fetched_at = excluded.fetched_at, releases = excluded.releases`,
		repositoryKey(list.RepositoryURL), list.ETag, storedTime(list.FetchedAt), string(releases))
	return err
}

func (records Records) ForgetReleaseList(ctx context.Context, repositoryURL string) error {
	_, err := records.database.ExecContext(ctx, `DELETE FROM backend_release_lists WHERE repository = ?`, repositoryKey(repositoryURL))
	return err
}

func repositoryKey(repositoryURL string) string {
	return strings.ToLower(repositoryURL)
}
