package backendmanagement

import (
	"context"
	"log"
	"maps"
	"runtime"
	"sync"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendlaunch"
	"tensors-router/internal/backendrelease"
	"tensors-router/internal/backendsettings"
	"tensors-router/internal/config"
	"tensors-router/internal/hardware"
)

type Runtimes interface {
	ReplaceBackend(ctx context.Context, backendID string, change backendlaunch.Change) error
	RunningBackendInstallations(backendID string) []backendlaunch.Installation
}

type Config struct {
	Settings     *backendsettings.Manager
	Inventory    *backendinventory.Store
	RouterStart  config.Config
	Hardware     hardware.Source
	MeasureSpace backendinventory.SpaceMeter
	Logger       *log.Logger
}

func (config Config) spaceMeter() backendinventory.SpaceMeter {
	if config.MeasureSpace == nil {
		return backendinventory.DiskSpace
	}
	return config.MeasureSpace
}

type Manager struct {
	settings     *backendsettings.Manager
	inventory    *backendinventory.Store
	directory    backendinventory.Directory
	configured   []configuredBinary
	updates      config.UpdatesConfig
	selections   map[string]*backendlaunch.Selection
	operations   *operations
	logger       *log.Logger
	platform     backendinventory.Platform
	measureSpace backendinventory.SpaceMeter
	releases     *releaseSources
	downloads    downloads
	now          func() time.Time

	runtimesMu sync.RWMutex
	runtimes   Runtimes
}

func New(config Config) *Manager {
	directory := backendinventory.NewDirectory(config.RouterStart.Backend.ManagementDir)
	guarded := backendrelease.NewGuardedClient()
	return &Manager{
		settings:     config.Settings,
		inventory:    config.Inventory,
		directory:    directory,
		configured:   configuredBinaries(config.RouterStart),
		selections:   ConfiguredSelections(config.RouterStart),
		operations:   newOperations(),
		logger:       config.Logger,
		platform:     backendinventory.Platform{OS: runtime.GOOS, Architecture: runtime.GOARCH},
		measureSpace: config.spaceMeter(),
		releases:     newReleaseSources(config, directory, guarded),
		downloads:    downloads{client: guarded, longestPause: longestDownloadPause},
		now:          time.Now,
		updates:      config.RouterStart.Updates,
	}
}

func (manager *Manager) Selections() map[string]*backendlaunch.Selection {
	return maps.Clone(manager.selections)
}

func (manager *Manager) ConnectRuntimes(runtimes Runtimes) {
	manager.runtimesMu.Lock()
	defer manager.runtimesMu.Unlock()
	manager.runtimes = runtimes
}

func (manager *Manager) connectedRuntimes() (Runtimes, error) {
	manager.runtimesMu.RLock()
	defer manager.runtimesMu.RUnlock()
	if manager.runtimes == nil {
		return nil, ErrStarting
	}
	return manager.runtimes, nil
}

func (manager *Manager) Close(ctx context.Context) error {
	return manager.operations.close(ctx)
}

func (manager *Manager) LatestOperation(backendID string) (Progress, bool) {
	operation, exists := manager.operations.latestFor(backendID)
	if !exists {
		return Progress{}, false
	}
	return operation.Progress(), true
}

func (manager *Manager) CancelOperation(backendID string) error {
	operation, exists := manager.operations.latestFor(backendID)
	if !exists {
		return ErrNotCancellable
	}
	return operation.Cancel()
}

type task struct {
	subject  backendinventory.EventSubject
	mayBegin func() error
	run      func(ctx context.Context, operation *Operation) error
}

func (manager *Manager) begin(task task) (*Operation, error) {
	if _, known := backendkind.Lookup(task.subject.BackendID); !known {
		return nil, invalidRequest("unknown backend %q", task.subject.BackendID)
	}
	operation, err := manager.operations.reserve(task.subject)
	if err != nil {
		return nil, err
	}
	err = manager.requireEnabled()
	if err == nil {
		err = task.mayBegin()
	}
	if err != nil {
		manager.operations.discard(operation)
		return nil, err
	}
	manager.launch(operation, func(ctx context.Context) error { return task.run(ctx, operation) })
	return operation, nil
}

func (manager *Manager) launch(operation *Operation, work func(ctx context.Context) error) {
	subject := operation.subject()
	manager.operations.run(operation, func(ctx context.Context) error {
		err := work(ctx)
		manager.logger.Printf("backend operation finished backend=%s action=%s installation=%s error=%v", subject.BackendID, subject.Action, subject.InstallationID, err)
		return err
	})
}

func (manager *Manager) requireEnabled() error {
	decision := manager.settings.Decision()
	switch {
	case decision.Locked():
		return backendsettings.ErrLocked
	case decision.Source != backendsettings.SourceDatabase:
		return backendsettings.ErrDisabled
	default:
		return nil
	}
}
