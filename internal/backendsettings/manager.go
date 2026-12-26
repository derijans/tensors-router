package backendsettings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"tensors-router/internal/config"
)

var (
	ErrLocked   = errors.New("backend.force_disable_backend_management in config.yaml keeps backend management off")
	ErrDisabled = errors.New("backend management is not enabled on this node")
)

type Manager struct {
	store   *Store
	file    config.Config
	running config.Config

	mu      sync.RWMutex
	current resolution
}

type Outcome struct {
	Decision             Decision
	NotImported          []string
	PendingRouterRestart []string
}

func Open(ctx context.Context, store *Store, file config.Config) (*Manager, error) {
	state, err := store.State(ctx)
	if err != nil {
		return nil, fmt.Errorf("read backend settings from the router database: %w", err)
	}
	current, err := resolve(file, state)
	if err != nil && current.decision.Source == SourceDatabase {
		return nil, fmt.Errorf("backend settings stored in the router database cannot be used: %w; correct a conflicting value in config.yaml, or set backend.force_disable_backend_management: true there to start with its backend settings instead", err)
	}
	if err != nil {
		return nil, err
	}
	return &Manager{store: store, file: file, running: current.effective, current: current}, nil
}

func (manager *Manager) Decision() Decision {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	return manager.current.decision
}

func (manager *Manager) Effective() config.Config {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	return manager.current.effective
}

func (manager *Manager) PendingRouterRestart() []string {
	return keysPendingRouterRestart(manager.running, manager.Effective())
}

type EnablingStep func(ctx context.Context, transaction *sql.Tx) error

func (manager *Manager) Enable(ctx context.Context, steps ...EnablingStep) (Outcome, error) {
	var notImported []string
	outcome, err := manager.change(ctx, func(change *stateChange) error {
		if change.neverImported() {
			imported, err := ImportFrom(manager.file)
			if err != nil {
				return asInvalidSettings(err)
			}
			notImported = imported.NotImported
			if err := change.putValues(ctx, imported.Values); err != nil {
				return err
			}
		}
		if err := change.runSteps(ctx, steps); err != nil {
			return err
		}
		return change.putSwitch(ctx, true)
	})
	outcome.NotImported = notImported
	return outcome, err
}

func (manager *Manager) Disable(ctx context.Context) (Outcome, error) {
	return manager.change(ctx, func(change *stateChange) error {
		if !change.state.Switch.Enabled {
			return ErrDisabled
		}
		return change.putSwitch(ctx, false)
	})
}

func (manager *Manager) ImportAgain(ctx context.Context, file config.Config, steps ...EnablingStep) (Outcome, error) {
	imported, err := ImportFrom(file)
	if err != nil {
		return Outcome{}, asInvalidSettings(err)
	}
	if _, err := checkedOverlay(file, imported.Values); err != nil {
		return Outcome{}, err
	}
	outcome, err := manager.change(ctx, func(change *stateChange) error {
		if change.neverImported() {
			return ErrDisabled
		}
		if err := change.runSteps(ctx, steps); err != nil {
			return err
		}
		return change.putValues(ctx, imported.Values)
	})
	outcome.NotImported = imported.NotImported
	return outcome, err
}

func (manager *Manager) change(ctx context.Context, edit func(*stateChange) error) (Outcome, error) {
	if manager.file.Backend.ForceDisableBackendManagement {
		return Outcome{}, ErrLocked
	}
	manager.mu.Lock()
	defer manager.mu.Unlock()
	var next resolution
	err := manager.store.update(ctx, func(change *stateChange) error {
		if err := edit(change); err != nil {
			return err
		}
		var err error
		next, err = resolve(manager.file, change.state)
		return err
	})
	if err != nil {
		return Outcome{}, err
	}
	manager.current = next
	return Outcome{Decision: next.decision, PendingRouterRestart: keysPendingRouterRestart(manager.running, next.effective)}, nil
}
