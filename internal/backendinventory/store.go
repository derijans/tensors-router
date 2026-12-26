package backendinventory

import (
	"context"
	"database/sql"
	"time"
)

type Store struct {
	writer *sql.DB
	reader *sql.DB
}

func NewStore(writer *sql.DB, reader *sql.DB) *Store {
	return &Store{writer: writer, reader: reader}
}

func (store *Store) Read() Records {
	return Records{database: store.reader}
}

func (store *Store) Change(ctx context.Context, edit func(Records) error) error {
	transaction, err := store.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = transaction.Rollback() }()
	if err := edit(RecordsIn(transaction)); err != nil {
		return err
	}
	return transaction.Commit()
}

type querier interface {
	ExecContext(ctx context.Context, query string, arguments ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, arguments ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, arguments ...any) *sql.Row
}

type Records struct {
	database querier
}

func RecordsIn(transaction *sql.Tx) Records {
	return Records{database: transaction}
}

func storedTime(value time.Time) int64 {
	if value.IsZero() {
		return 0
	}
	return value.UnixMilli()
}

func loadedTime(stored int64) time.Time {
	if stored == 0 {
		return time.Time{}
	}
	return time.UnixMilli(stored).UTC()
}

func currentTime() int64 {
	return storedTime(time.Now())
}
