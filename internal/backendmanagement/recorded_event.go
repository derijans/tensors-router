package backendmanagement

import (
	"context"
	"errors"

	"tensors-router/internal/backendinventory"
)

type recordedEvent struct {
	id int64
}

func (event recordedEvent) succeed(ctx context.Context, records backendinventory.Records) error {
	return event.succeedWith(ctx, records, "")
}

func (event recordedEvent) succeedWith(ctx context.Context, records backendinventory.Records, detail string) error {
	return records.FinishEvent(ctx, event.id, backendinventory.ResultSucceeded, detail)
}

func (manager *Manager) recordEvent(ctx context.Context, subject backendinventory.EventSubject, work func(recordedEvent) error) error {
	var event recordedEvent
	if err := manager.inventory.Change(ctx, func(records backendinventory.Records) error {
		var err error
		event.id, err = records.BeginEvent(ctx, subject)
		return err
	}); err != nil {
		return err
	}
	workErr := work(event)
	if workErr == nil {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	storeErr := manager.inventory.Change(ctx, func(records backendinventory.Records) error {
		return records.FinishEvent(ctx, event.id, resultOf(workErr), workErr.Error())
	})
	if storeErr != nil {
		manager.logger.Printf("backend event was not finished backend=%s action=%s error=%v", subject.BackendID, subject.Action, storeErr)
	}
	return workErr
}

func resultOf(err error) backendinventory.Result {
	if errors.Is(err, ErrCancelled) || errors.Is(err, ErrClosing) || errors.Is(err, context.Canceled) {
		return backendinventory.ResultCancelled
	}
	return backendinventory.ResultFailed
}
