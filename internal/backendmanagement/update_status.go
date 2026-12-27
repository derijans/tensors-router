package backendmanagement

import (
	"context"

	"tensors-router/internal/backendinventory"
)

type UpdateState string

const (
	UpdateNotOffered     UpdateState = "not_offered"
	UpdateNotChecked     UpdateState = "not_checked"
	UpdateCheckFailed    UpdateState = "check_failed"
	UpdateNoBuild        UpdateState = "no_build"
	UpdateNeedsChoice    UpdateState = "needs_choice"
	UpdateNotInstalled   UpdateState = "not_installed"
	UpdateNotInUse       UpdateState = "installed_not_in_use"
	UpdateUnknownVersion UpdateState = "unknown_version"
	UpdateUpToDate       UpdateState = "up_to_date"
	UpdateAvailable      UpdateState = "available"
)

type UpdateStatus struct {
	State UpdateState
	Check backendinventory.UpdateCheck
}

func (manager *Manager) UpdateStatus(ctx context.Context, backendID string) (UpdateStatus, error) {
	source, err := manager.Source(ctx, backendID)
	if err != nil {
		return UpdateStatus{}, err
	}
	if source.Kind == backendinventory.SourceGitHub {
		return UpdateStatus{State: UpdateNotOffered}, nil
	}
	check, err := manager.inventory.Read().UpdateCheck(ctx, backendID)
	if err != nil {
		return UpdateStatus{}, err
	}
	active, installed, err := manager.activeInstallation(ctx, backendID)
	if err != nil {
		return UpdateStatus{}, err
	}
	if source.Kind == backendinventory.SourceLink {
		history, err := manager.inventory.Read().Installations(ctx)
		return UpdateStatus{State: linkState(check, source, active, installationsOf(backendID, history)), Check: check}, err
	}
	return UpdateStatus{State: updateState(check, active, installed), Check: check}, nil
}

func (manager *Manager) activeInstallation(ctx context.Context, backendID string) (backendinventory.Installation, bool, error) {
	records := manager.inventory.Read()
	active, exists, err := records.Active(ctx, backendID)
	if err != nil || !exists {
		return backendinventory.Installation{}, false, err
	}
	installation, err := records.Installation(ctx, active.InstallationID)
	return installation, err == nil, err
}

func updateState(check backendinventory.UpdateCheck, active backendinventory.Installation, installed bool) UpdateState {
	found := check.Found
	switch {
	case check.CheckedAt.IsZero():
		return UpdateNotChecked
	case check.Error != "":
		return UpdateCheckFailed
	case found == nil || len(found.Files) == 0 && !found.NeedsChoice:
		return UpdateNoBuild
	case installed && active.CameFromSameProgramAs(found.Files):
		return UpdateUpToDate
	case installed && active.ReleaseID == found.ReleaseID && found.Rolling:
		return UpdateAvailable
	case installed && active.ReleaseID == found.ReleaseID:
		return UpdateUpToDate
	case installed && (active.ReleaseID == "" || active.ReleasePublishedAt.IsZero()):
		return UpdateUnknownVersion
	case installed && !found.PublishedAt.After(active.ReleasePublishedAt):
		return UpdateUpToDate
	case found.NeedsChoice:
		return UpdateNeedsChoice
	case !installed:
		return UpdateNotInstalled
	default:
		return UpdateAvailable
	}
}
