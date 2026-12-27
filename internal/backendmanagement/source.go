package backendmanagement

import (
	"context"
	"errors"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease"
)

func (manager *Manager) Source(ctx context.Context, backendID string) (backendinventory.Source, error) {
	if _, known := backendkind.Lookup(backendID); !known {
		return backendinventory.Source{}, invalidRequest("unknown backend %q", backendID)
	}
	return manager.inventory.Read().Source(ctx, backendID)
}

func (manager *Manager) SetSource(ctx context.Context, source backendinventory.Source) (backendinventory.Source, error) {
	if err := manager.requireEnabled(); err != nil {
		return backendinventory.Source{}, err
	}
	normalized, err := source.Normalized()
	if err != nil {
		return backendinventory.Source{}, &InvalidRequestError{cause: err}
	}
	err = manager.inventory.Change(ctx, func(records backendinventory.Records) error {
		return replaceSource(ctx, records, normalized)
	})
	if err != nil {
		return backendinventory.Source{}, err
	}
	return manager.inventory.Read().Source(ctx, normalized.BackendID)
}

func replaceSource(ctx context.Context, records backendinventory.Records, next backendinventory.Source) error {
	previous, err := records.Source(ctx, next.BackendID)
	if err != nil {
		return err
	}
	if previous.SameOrigin(next) {
		return records.PutSource(ctx, next)
	}
	forgotten := records.ForgetUpdateCheck(ctx, next.BackendID)
	if previous.Kind == backendinventory.SourceGitHub {
		forgotten = errors.Join(forgotten, records.ForgetReleaseList(ctx, previous.RepositoryURL))
	}
	if linked, isReleaseFile := backendrelease.ParseGitHubReleaseFile(previous.LinkURL); isReleaseFile {
		forgotten = errors.Join(forgotten, records.ForgetReleaseList(ctx, taggedReleaseAddress(linked.Repository.URL(), linked.Tag)))
	}
	subject := backendinventory.EventSubject{BackendID: next.BackendID, Action: backendinventory.ActionChangeSource}
	return errors.Join(forgotten, records.PutSource(ctx, next), records.AddEvent(ctx, subject, backendinventory.ResultSucceeded, next.String()))
}
