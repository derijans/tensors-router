package backendmanagement

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease"
)

const (
	shortestTimeBetweenChecks = time.Minute
	longestRetryDelay         = 24 * time.Hour
)

type CheckTooSoonError struct {
	RetryAt time.Time
}

func (err *CheckTooSoonError) Error() string {
	return fmt.Sprintf("this backend was checked less than %s ago", shortestTimeBetweenChecks)
}

func (manager *Manager) CheckForUpdate(ctx context.Context, backendID string) (UpdateStatus, error) {
	kind, known := backendkind.Lookup(backendID)
	if !known {
		return UpdateStatus{}, invalidRequest("unknown backend %q", backendID)
	}
	var checkErr error
	err := manager.withReleaseSources(ctx, func(ctx context.Context) error {
		source, err := manager.requireSource(ctx, backendID, backendinventory.SourceOfficial, backendinventory.SourceLink)
		if err != nil {
			return err
		}
		previous, err := manager.inventory.Read().UpdateCheck(ctx, backendID)
		if err != nil {
			return err
		}
		if err := mayCheckAgain(previous, manager.now()); err != nil {
			return err
		}
		found, err := manager.newestOf(ctx, kind, source)
		if ended := context.Cause(ctx); err != nil && ended != nil && !errors.Is(ended, errLookupTooSlow) {
			return ended
		}
		checkErr = err
		return manager.storeCheck(context.WithoutCancel(ctx), source, checkResult(previous, found, err, manager.now()))
	})
	if err != nil {
		return UpdateStatus{}, err
	}
	status, err := manager.UpdateStatus(ctx, backendID)
	return status, errors.Join(checkErr, err)
}

func (manager *Manager) newestOf(ctx context.Context, kind backendkind.Kind, source backendinventory.Source) (*backendinventory.FoundRelease, error) {
	if source.Kind == backendinventory.SourceLink {
		return manager.lookAtLink(ctx, source)
	}
	rollingFile, err := manager.rollingFileInUse(ctx, kind.ID)
	if err != nil {
		return nil, err
	}
	offer, err := manager.releases.official(kind).Newest(ctx, manager.releases.node(ctx), rollingFile)
	if err != nil {
		return nil, err
	}
	return foundRelease(offer), nil
}

func (manager *Manager) withReleaseSources(ctx context.Context, work func(ctx context.Context) error) error {
	if err := manager.requireEnabled(); err != nil {
		return err
	}
	ctx, finished, err := manager.operations.join(ctx)
	if err != nil {
		return err
	}
	defer finished()
	ctx, leave, err := manager.releases.enter(ctx)
	if err != nil {
		return err
	}
	defer leave()
	return work(ctx)
}

func (manager *Manager) requireSource(ctx context.Context, backendID string, wanted ...backendinventory.SourceKind) (backendinventory.Source, error) {
	source, err := manager.Source(ctx, backendID)
	if err == nil && !slices.Contains(wanted, source.Kind) {
		err = invalidRequest("this needs one of the sources %q, but %s uses the source %q", wanted, backendID, source.Kind)
	}
	return source, err
}

func mayCheckAgain(previous backendinventory.UpdateCheck, now time.Time) error {
	if wait := previous.RetryAt.Sub(now); wait > 0 && wait <= longestRetryDelay {
		return &backendrelease.RateLimitError{Until: previous.RetryAt}
	}
	if age := now.Sub(previous.CheckedAt); age >= 0 && age < shortestTimeBetweenChecks {
		return &CheckTooSoonError{RetryAt: previous.CheckedAt.Add(shortestTimeBetweenChecks)}
	}
	return nil
}

func checkResult(previous backendinventory.UpdateCheck, found *backendinventory.FoundRelease, checkErr error, now time.Time) backendinventory.UpdateCheck {
	next := backendinventory.UpdateCheck{BackendID: previous.BackendID, CheckedAt: now}
	if checkErr == nil {
		next.SucceededAt, next.Found = now, found
		return next
	}
	next.SucceededAt, next.Found, next.Error = previous.SucceededAt, previous.Found, checkErr.Error()
	var limited *backendrelease.RateLimitError
	if errors.As(checkErr, &limited) {
		next.RetryAt = limited.Until
	}
	return next
}

func foundRelease(offer backendrelease.UpdateOffer) *backendinventory.FoundRelease {
	return &backendinventory.FoundRelease{
		ReleaseID: offer.Release.ID, Version: offer.Release.Tag, PublishedAt: offer.Release.PublishedAt,
		Build: offer.Build.Label(), Files: recordedFiles(offer.Files), Trust: releaseTrust(offer.Signed),
		Fallback: offer.Fallback, Rolling: offer.Release.Rolling, NeedsChoice: offer.NeedsChoice, Reason: offer.Reason,
	}
}

func recordedFiles(files []backendrelease.Asset) []backendinventory.Payload {
	recorded := make([]backendinventory.Payload, len(files))
	for index, file := range files {
		recorded[index] = backendinventory.Payload{Name: file.Name, SHA256: file.SHA256, SizeBytes: file.Size}
	}
	return recorded
}

func releaseTrust(signed bool) backendinventory.Trust {
	if signed {
		return backendinventory.TrustSigned
	}
	return backendinventory.TrustGitHubChecksum
}

func (manager *Manager) storeCheck(ctx context.Context, checked backendinventory.Source, check backendinventory.UpdateCheck) error {
	return manager.inventory.Change(ctx, func(records backendinventory.Records) error {
		current, err := records.Source(ctx, checked.BackendID)
		if err != nil {
			return err
		}
		if !current.SameOrigin(checked) {
			return ErrSourceChanged
		}
		return records.PutUpdateCheck(ctx, check)
	})
}
