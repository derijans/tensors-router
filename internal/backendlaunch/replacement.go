package backendlaunch

import (
	"context"
	"errors"
	"fmt"
)

type Change interface {
	Apply()
	Commit(ctx context.Context) error
	Revert(ctx context.Context) error
}

type ProcessSwitch struct {
	ToCurrentProfile  func(ctx context.Context) error
	ToPreviousProfile func(ctx context.Context) error
}

type ReplacementError struct {
	Cause         error
	RollbackError error
}

func (err *ReplacementError) Error() string {
	if err.RollbackError != nil {
		return fmt.Sprintf("the backend could not be replaced: %v; going back to the previous one failed as well: %v", err.Cause, err.RollbackError)
	}
	return fmt.Sprintf("the backend could not be replaced and the previous one is used again: %v", err.Cause)
}

func (err *ReplacementError) Unwrap() []error {
	return []error{err.Cause, err.RollbackError}
}

func Replace(ctx context.Context, change Change, process ProcessSwitch) error {
	change.Apply()
	cause := process.ToCurrentProfile(ctx)
	if cause == nil {
		cause = change.Commit(ctx)
	}
	if cause == nil {
		return nil
	}
	revertErr := change.Revert(ctx)
	restoreErr := process.ToPreviousProfile(ctx)
	return &ReplacementError{Cause: cause, RollbackError: errors.Join(revertErr, restoreErr)}
}

type installationChange struct {
	selection           *Selection
	installation        Installation
	save                func(ctx context.Context) error
	selectPreviousAgain func()
}

func SwitchInstallation(selection *Selection, installation Installation, save func(ctx context.Context) error) Change {
	return &installationChange{selection: selection, installation: installation, save: save}
}

func (change *installationChange) Apply() {
	change.selectPreviousAgain = change.selection.Select(change.installation)
}

func (change *installationChange) Commit(ctx context.Context) error {
	return change.save(ctx)
}

func (change *installationChange) Revert(context.Context) error {
	change.selectPreviousAgain()
	return nil
}
