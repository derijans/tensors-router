package backendmanagement

import (
	"errors"
	"fmt"

	"tensors-router/internal/backendinventory"
)

var (
	ErrOperationActive      = errors.New("another operation is running for this backend")
	ErrClosing              = errors.New("the router is shutting down and starts no new backend operation")
	ErrCancelled            = errors.New("the operation was cancelled")
	ErrNotCancellable       = errors.New("no operation of this backend can be cancelled now")
	ErrStarting             = errors.New("the router is still starting")
	ErrInstallationActive   = errors.New("the files of the active backend cannot be deleted; activate another installation first")
	ErrInstallationInUse    = errors.New("a running backend still uses these files; try again when it has stopped")
	ErrNotManaged           = errors.New("these files were on disk before backend management was enabled, so they are not deleted")
	ErrFilesDeleted         = errors.New("the files of this installation were deleted; install it again to use it")
	ErrFilesHeld            = errors.New("another program still holds files of this installation; the deletion continues at the next router start or when it is requested again")
	ErrSourceChanged        = errors.New("the source of this backend changed meanwhile; check again")
	ErrUncheckedNotAccepted = errors.New("no SHA-256 is stored for this link, so nothing vouches for the file; confirm the link to install the file unchecked")
	errSettingsApplyLater   = errors.New("the settings are saved and apply at the next start of this backend")
	errInterrupted          = errors.New("the router stopped before this was finished")
)

type InvalidRequestError struct {
	cause error
}

func (err *InvalidRequestError) Error() string { return err.cause.Error() }

func (err *InvalidRequestError) Unwrap() error { return err.cause }

func invalidRequest(format string, arguments ...any) error {
	return &InvalidRequestError{cause: fmt.Errorf(format, arguments...)}
}

type UnexpectedFileError struct {
	problem string
}

func (err *UnexpectedFileError) Error() string { return err.problem }

func unexpectedFile(format string, arguments ...any) error {
	return &UnexpectedFileError{problem: fmt.Sprintf(format, arguments...)}
}

type UnusableFilesError struct {
	Installation backendinventory.Installation
	State        backendinventory.FileState
}

func (err *UnusableFilesError) Error() string {
	name := err.Installation.BackendID + " " + versionLabel(err.Installation)
	switch err.State {
	case backendinventory.FilesChanged:
		return fmt.Sprintf("%s is not started because its files changed after the installation; activate another installation or install it again", name)
	case backendinventory.FilesMissing:
		return fmt.Sprintf("%s is not started because its files are missing; activate another installation or install it again", name)
	default:
		return fmt.Sprintf("%s is not started because its files were deleted; activate another installation or install it again", name)
	}
}

func versionLabel(installation backendinventory.Installation) string {
	if installation.Version == "" {
		return "of unknown version"
	}
	return installation.Version
}
