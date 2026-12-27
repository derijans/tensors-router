package backendmanagement

import (
	"context"
	"errors"
	"slices"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendlaunch"
)

type BackendOverview struct {
	Kind          backendkind.Kind
	Selected      backendlaunch.Installation
	WrapperPath   string
	Unavailable   error
	Running       []backendlaunch.Installation
	Active        backendinventory.Active
	Installations []backendinventory.Installation
	Source        backendinventory.Source
	Update        UpdateStatus
	Operation     *Progress
}

func (manager *Manager) ManagementDirectory() string {
	return manager.directory.Path()
}

func (manager *Manager) Overview(ctx context.Context) ([]BackendOverview, error) {
	history, err := manager.inventory.Read().Installations(ctx)
	if err != nil {
		return nil, err
	}
	overviews := make([]BackendOverview, 0, len(manager.selections))
	for _, kind := range backendkind.All() {
		overview, err := manager.overviewOf(ctx, kind)
		if err != nil {
			return nil, err
		}
		overview.Installations = slices.DeleteFunc(slices.Clone(history), func(installation backendinventory.Installation) bool {
			return installation.BackendID != kind.ID
		})
		overviews = append(overviews, overview)
	}
	return overviews, nil
}

func (manager *Manager) overviewOf(ctx context.Context, kind backendkind.Kind) (BackendOverview, error) {
	overview := BackendOverview{Kind: kind, WrapperPath: wrapperPathOf(manager.settings.Effective(), kind.ID)}
	overview.Selected, overview.Unavailable = manager.selections[kind.ID].Current()
	if runtimes, err := manager.connectedRuntimes(); err == nil {
		overview.Running = runtimes.RunningBackendInstallations(kind.ID)
	}
	if progress, exists := manager.LatestOperation(kind.ID); exists {
		overview.Operation = &progress
	}
	var activeErr, sourceErr, updateErr error
	overview.Active, _, activeErr = manager.inventory.Read().Active(ctx, kind.ID)
	overview.Source, sourceErr = manager.Source(ctx, kind.ID)
	overview.Update, updateErr = manager.UpdateStatus(ctx, kind.ID)
	return overview, errors.Join(activeErr, sourceErr, updateErr)
}

func (manager *Manager) Events(ctx context.Context, page backendinventory.EventPage) ([]backendinventory.Event, error) {
	return manager.inventory.Read().Events(ctx, page)
}
