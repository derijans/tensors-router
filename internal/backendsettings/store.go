package backendsettings

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Switch struct {
	Enabled         bool
	FirstImportedAt time.Time
	ChangedAt       time.Time
}

type State struct {
	Switch Switch
	Values Values
}

type Store struct {
	writer *sql.DB
	reader *sql.DB
}

func NewStore(writer *sql.DB, reader *sql.DB) *Store {
	return &Store{writer: writer, reader: reader}
}

func (store *Store) State(ctx context.Context) (State, error) {
	transaction, err := store.reader.BeginTx(ctx, nil)
	if err != nil {
		return State{}, err
	}
	defer func() { _ = transaction.Rollback() }()
	return readState(ctx, transaction)
}

func (store *Store) update(ctx context.Context, apply func(*stateChange) error) error {
	transaction, err := store.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = transaction.Rollback() }()
	state, err := readState(ctx, transaction)
	if err != nil {
		return err
	}
	if err := apply(&stateChange{transaction: transaction, state: state, now: time.Now().UTC()}); err != nil {
		return err
	}
	return transaction.Commit()
}

type stateChange struct {
	transaction *sql.Tx
	state       State
	now         time.Time
}

func (change *stateChange) neverImported() bool {
	return change.state.Switch.FirstImportedAt.IsZero()
}

func (change *stateChange) putValues(ctx context.Context, normalized Values) error {
	for key, value := range normalized {
		if _, err := change.transaction.ExecContext(ctx, `INSERT INTO backend_settings (key, value, updated_at) VALUES (?, ?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, key, value, change.now.UnixMilli()); err != nil {
			return err
		}
		change.state.Values[key] = value
	}
	return nil
}

func (change *stateChange) putSwitch(ctx context.Context, enabled bool) error {
	next := Switch{Enabled: enabled, FirstImportedAt: change.state.Switch.FirstImportedAt, ChangedAt: change.now}
	if next.FirstImportedAt.IsZero() {
		next.FirstImportedAt = change.now
	}
	if _, err := change.transaction.ExecContext(ctx, `INSERT INTO backend_management (id, enabled, first_imported_at, changed_at) VALUES (1, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET enabled = excluded.enabled, changed_at = excluded.changed_at`,
		next.Enabled, next.FirstImportedAt.UnixMilli(), next.ChangedAt.UnixMilli()); err != nil {
		return err
	}
	change.state.Switch = next
	return nil
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, arguments ...any) *sql.Row
}

func readState(ctx context.Context, transaction *sql.Tx) (State, error) {
	management, err := readSwitch(ctx, transaction)
	if err != nil {
		return State{}, err
	}
	rows, err := transaction.QueryContext(ctx, `SELECT key, value FROM backend_settings`)
	if err != nil {
		return State{}, err
	}
	defer rows.Close()
	values := Values{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return State{}, err
		}
		values[key] = value
	}
	return State{Switch: management, Values: values}, rows.Err()
}

func readSwitch(ctx context.Context, database rowQuerier) (Switch, error) {
	var enabled bool
	var firstImportedAt, changedAt int64
	err := database.QueryRowContext(ctx, `SELECT enabled, first_imported_at, changed_at FROM backend_management WHERE id = 1`).Scan(&enabled, &firstImportedAt, &changedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Switch{}, nil
	}
	if err != nil {
		return Switch{}, err
	}
	return Switch{Enabled: enabled, FirstImportedAt: time.UnixMilli(firstImportedAt).UTC(), ChangedAt: time.UnixMilli(changedAt).UTC()}, nil
}

func (change *stateChange) runSteps(ctx context.Context, steps []EnablingStep) error {
	for _, step := range steps {
		if err := step(ctx, change.transaction); err != nil {
			return err
		}
	}
	return nil
}
