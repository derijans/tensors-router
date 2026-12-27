package backendsettings

import (
	"context"
	"slices"
)

type ReversibleChange struct {
	Outcome
	manager  *Manager
	applied  Values
	previous Values
}

func (manager *Manager) Change(ctx context.Context, values Values) (Outcome, error) {
	change, err := manager.ChangeReversibly(ctx, values)
	if err != nil {
		return Outcome{}, err
	}
	return change.Outcome, nil
}

func (manager *Manager) ChangeReversibly(ctx context.Context, values Values) (*ReversibleChange, error) {
	normalized, err := normalizeValues(values)
	if err != nil {
		return nil, asInvalidSettings(err)
	}
	if err := checkOnNode(normalized); err != nil {
		return nil, asInvalidSettings(err)
	}
	previous := make(Values, len(normalized))
	outcome, err := manager.change(ctx, func(change *stateChange) error {
		if !change.state.Switch.Enabled {
			return ErrDisabled
		}
		for key := range normalized {
			field, _ := fieldFor(key)
			previous[key] = field.read(manager.current.effective)
		}
		return change.putValues(ctx, normalized)
	})
	if err != nil {
		return nil, err
	}
	return &ReversibleChange{Outcome: outcome, manager: manager, applied: normalized, previous: previous}, nil
}

func (change *ReversibleChange) UndoFor(ctx context.Context, backendID string) error {
	_, err := change.manager.change(ctx, func(state *stateChange) error {
		restored := Values{}
		for key, value := range change.previous {
			field, _ := fieldFor(key)
			changedAgain := state.state.Values[key] != change.applied[key]
			if field.BackendID == backendID && field.Applies == AppliesAtBackendStart && !changedAgain {
				restored[key] = value
			}
		}
		return state.putValues(ctx, restored)
	})
	return err
}

func BackendsRestartedFor(values Values) []string {
	backends := []string{}
	for key := range values {
		field, known := fieldFor(key)
		if known && field.Applies == AppliesAtBackendStart && !slices.Contains(backends, field.BackendID) {
			backends = append(backends, field.BackendID)
		}
	}
	slices.Sort(backends)
	return backends
}
