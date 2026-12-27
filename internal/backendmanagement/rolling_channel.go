package backendmanagement

import (
	"context"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
)

func isRollingBuild(installation backendinventory.Installation) bool {
	kind, known := backendkind.Lookup(installation.BackendID)
	return known && kind.RollingRelease != "" && installation.Origin == backendinventory.OriginOfficial && installation.ReleaseID == kind.RollingRelease
}

func (manager *Manager) rollingFileInUse(ctx context.Context, backendID string) (string, error) {
	active, installed, err := manager.activeInstallation(ctx, backendID)
	if err != nil || !installed || !isRollingBuild(active) || len(active.Payloads) == 0 {
		return "", err
	}
	return active.Payloads[0].Name, nil
}

func forgetCheckOfOtherChannel(ctx context.Context, records backendinventory.Records, next backendinventory.Installation) error {
	active, exists, err := records.Active(ctx, next.BackendID)
	if err != nil || !exists {
		return err
	}
	previous, err := records.Installation(ctx, active.InstallationID)
	if err != nil || isRollingBuild(previous) == isRollingBuild(next) {
		return err
	}
	check, err := records.UpdateCheck(ctx, next.BackendID)
	if err != nil || check.Found == nil || next.CameFromSameProgramAs(check.Found.Files) {
		return err
	}
	return records.ForgetUpdateCheck(ctx, next.BackendID)
}
