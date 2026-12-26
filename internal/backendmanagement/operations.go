package backendmanagement

import (
	"context"
	"sync"
	"time"

	"tensors-router/internal/backendinventory"
)

type operations struct {
	untilClose context.Context
	cancelAll  context.CancelCauseFunc
	running    sync.WaitGroup
	enterStep  func(Step)

	mu        sync.Mutex
	active    map[string]*Operation
	latest    map[string]*Operation
	exclusive bool
	closing   bool
}

func newOperations() *operations {
	untilClose, cancelAll := context.WithCancelCause(context.Background())
	return &operations{untilClose: untilClose, cancelAll: cancelAll, active: map[string]*Operation{}, latest: map[string]*Operation{}}
}

func (operations *operations) reserve(subject backendinventory.EventSubject) (*Operation, error) {
	operations.mu.Lock()
	defer operations.mu.Unlock()
	if operations.closing {
		return nil, ErrClosing
	}
	if operations.exclusive || operations.active[subject.BackendID] != nil {
		return nil, ErrOperationActive
	}
	ctx, cancel := context.WithCancelCause(operations.untilClose)
	operation := &Operation{ctx: ctx, cancel: cancel, done: make(chan struct{}), received: make(chan struct{}), enterStep: operations.enterStep, progress: Progress{
		OperationID:    backendinventory.NewInstallationID(),
		BackendID:      subject.BackendID,
		InstallationID: subject.InstallationID,
		Action:         subject.Action,
		Cancellable:    true,
		StartedAt:      time.Now().UTC(),
	}}
	operations.active[subject.BackendID] = operation
	operations.running.Add(1)
	return operation, nil
}

func (operations *operations) join(ctx context.Context) (joined context.Context, finished func(), err error) {
	operations.mu.Lock()
	defer operations.mu.Unlock()
	if operations.closing {
		return nil, nil, ErrClosing
	}
	operations.running.Add(1)
	joined, cancel := context.WithCancelCause(ctx)
	separate := context.AfterFunc(operations.untilClose, func() { cancel(context.Cause(operations.untilClose)) })
	return joined, func() {
		separate()
		cancel(nil)
		operations.running.Done()
	}, nil
}

func (operations *operations) discard(operation *Operation) {
	operation.cancel(nil)
	operations.release(operation)
}

func (operations *operations) release(operation *Operation) {
	operations.mu.Lock()
	delete(operations.active, operation.progress.BackendID)
	operations.mu.Unlock()
	operations.running.Done()
}

func (operations *operations) run(operation *Operation, work func(ctx context.Context) error) {
	operations.mu.Lock()
	operations.latest[operation.progress.BackendID] = operation
	operations.mu.Unlock()
	go func() {
		err := work(operation.ctx)
		operations.release(operation)
		operation.finish(err)
	}()
}

func (operations *operations) reserveAll() (release func(), err error) {
	operations.mu.Lock()
	defer operations.mu.Unlock()
	if operations.closing {
		return nil, ErrClosing
	}
	if operations.exclusive || len(operations.active) > 0 {
		return nil, ErrOperationActive
	}
	operations.exclusive = true
	return func() {
		operations.mu.Lock()
		defer operations.mu.Unlock()
		operations.exclusive = false
	}, nil
}

func (operations *operations) latestFor(backendID string) (*Operation, bool) {
	operations.mu.Lock()
	defer operations.mu.Unlock()
	operation, exists := operations.latest[backendID]
	return operation, exists
}

func (operations *operations) close(ctx context.Context) error {
	operations.mu.Lock()
	operations.closing = true
	operations.mu.Unlock()
	operations.cancelAll(ErrClosing)
	finished := make(chan struct{})
	go func() {
		operations.running.Wait()
		close(finished)
	}()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
