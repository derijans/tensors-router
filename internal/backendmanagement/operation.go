package backendmanagement

import (
	"context"
	"sync"
	"time"

	"tensors-router/internal/backendinventory"
)

type Step string

const (
	StepReceiving       Step = "receiving"
	StepUnpacking       Step = "unpacking"
	StepCheckingProgram Step = "checking_program"
	StepHashing         Step = "hashing"
	StepFinishing       Step = "finishing"
	StepRecording       Step = "recording"
	StepCleaningUp      Step = "cleaning_up"
	StepVerifying       Step = "verifying"
	StepTestStart       Step = "test_start"
	StepWaitingForIdle  Step = "waiting_for_idle"
	StepReplacing       Step = "replacing"
	StepDeleting        Step = "deleting"
)

type Progress struct {
	OperationID    string
	BackendID      string
	InstallationID string
	Action         backendinventory.Action
	Step           Step
	ReceivedBytes  int64
	ExpectedBytes  int64
	ReceivedFiles  []backendinventory.Payload
	Cancellable    bool
	StartedAt      time.Time
	FinishedAt     time.Time
	Note           string
	Err            error
}

func (progress Progress) Finished() bool {
	return !progress.FinishedAt.IsZero()
}

func (progress Progress) Result() backendinventory.Result {
	switch {
	case !progress.Finished():
		return backendinventory.ResultRunning
	case progress.Err != nil:
		return resultOf(progress.Err)
	default:
		return backendinventory.ResultSucceeded
	}
}

type Operation struct {
	ctx       context.Context
	cancel    context.CancelCauseFunc
	done      chan struct{}
	received  chan struct{}
	enterStep func(Step)

	mu       sync.Mutex
	progress Progress
}

func (operation *Operation) Progress() Progress {
	operation.mu.Lock()
	defer operation.mu.Unlock()
	return operation.progress
}

func (operation *Operation) Wait(ctx context.Context) error {
	select {
	case <-operation.done:
		return operation.Progress().Err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (operation *Operation) AwaitReceivedFiles() error {
	select {
	case <-operation.received:
		return nil
	case <-operation.done:
		return operation.Progress().Err
	}
}

func (operation *Operation) subject() backendinventory.EventSubject {
	progress := operation.Progress()
	return backendinventory.EventSubject{BackendID: progress.BackendID, InstallationID: progress.InstallationID, Action: progress.Action}
}

func (operation *Operation) Cancel() error {
	operation.mu.Lock()
	defer operation.mu.Unlock()
	if !operation.progress.Cancellable || operation.progress.Finished() {
		return ErrNotCancellable
	}
	operation.cancel(ErrCancelled)
	return nil
}

func (operation *Operation) enter(step Step) {
	operation.update(func(progress *Progress) { progress.Step = step })
	if operation.enterStep != nil {
		operation.enterStep(step)
	}
}

func (operation *Operation) enterUncancellable(step Step) {
	operation.update(func(progress *Progress) { progress.Cancellable = false })
	operation.enter(step)
}

func (operation *Operation) expect(bytes int64) {
	operation.update(func(progress *Progress) { progress.ExpectedBytes = bytes })
}

func (operation *Operation) recordReceived(files []backendinventory.Payload) {
	operation.update(func(progress *Progress) { progress.ReceivedFiles = files })
	close(operation.received)
}

func (operation *Operation) useInstalled(installationID string, note string) {
	operation.update(func(progress *Progress) { progress.InstallationID, progress.Note = installationID, note })
}

func (operation *Operation) Write(content []byte) (int, error) {
	operation.update(func(progress *Progress) { progress.ReceivedBytes += int64(len(content)) })
	return len(content), nil
}

func (operation *Operation) finish(err error) {
	operation.update(func(progress *Progress) {
		progress.Err = err
		progress.Cancellable = false
		progress.FinishedAt = time.Now().UTC()
	})
	operation.cancel(nil)
	close(operation.done)
}

func (operation *Operation) update(change func(*Progress)) {
	operation.mu.Lock()
	defer operation.mu.Unlock()
	change(&operation.progress)
}
