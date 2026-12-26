package backendinventory

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Action string

const (
	ActionInstall        Action = "install"
	ActionActivate       Action = "activate"
	ActionDeleteFiles    Action = "delete_files"
	ActionRecordExisting Action = "record_existing"
	ActionCheckFiles     Action = "check_files"
	ActionChangeSource   Action = "change_source"
	ActionApplySettings  Action = "apply_settings"
)

type Result string

const (
	ResultRunning   Result = "running"
	ResultSucceeded Result = "succeeded"
	ResultFailed    Result = "failed"
	ResultCancelled Result = "cancelled"
)

const maximumDetailLength = 2000

type Event struct {
	ID             int64
	BackendID      string
	InstallationID string
	Action         Action
	Result         Result
	Detail         string
	StartedAt      time.Time
	FinishedAt     time.Time
}

type EventSubject struct {
	BackendID      string
	InstallationID string
	Action         Action
}

func (records Records) BeginEvent(ctx context.Context, subject EventSubject) (int64, error) {
	return records.insertEvent(ctx, subject, ResultRunning, "", 0)
}

func (records Records) AddEvent(ctx context.Context, subject EventSubject, result Result, detail string) error {
	_, err := records.insertEvent(ctx, subject, result, detail, currentTime())
	return err
}

func (records Records) insertEvent(ctx context.Context, subject EventSubject, result Result, detail string, finishedAt int64) (int64, error) {
	inserted, err := records.database.ExecContext(ctx, `INSERT INTO backend_events (backend_id, installation_id, action, result, detail, started_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, subject.BackendID, subject.InstallationID, subject.Action, result, multipleLines(detail, maximumDetailLength), currentTime(), finishedAt)
	if err != nil {
		return 0, err
	}
	return inserted.LastInsertId()
}

func (records Records) FinishEvent(ctx context.Context, eventID int64, result Result, detail string) error {
	updated, err := records.database.ExecContext(ctx, `UPDATE backend_events SET result = ?, detail = ?, finished_at = ? WHERE id = ? AND result = ?`,
		result, multipleLines(detail, maximumDetailLength), currentTime(), eventID, ResultRunning)
	if err != nil {
		return err
	}
	changed, err := updated.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return fmt.Errorf("backend event %d is not running", eventID)
	}
	return nil
}

const eventColumns = `id, backend_id, installation_id, action, result, detail, started_at, finished_at`

type EventPage struct {
	BackendID string
	BeforeID  int64
	Limit     int
}

func (records Records) Events(ctx context.Context, page EventPage) ([]Event, error) {
	return records.queryEvents(ctx, `SELECT `+eventColumns+` FROM backend_events WHERE backend_id = ? AND (? = 0 OR id < ?) ORDER BY id DESC LIMIT ?`,
		page.BackendID, page.BeforeID, page.BeforeID, page.Limit)
}

func (records Records) RunningEvents(ctx context.Context) ([]Event, error) {
	return records.queryEvents(ctx, `SELECT `+eventColumns+` FROM backend_events WHERE result = ? ORDER BY id`, ResultRunning)
}

func (records Records) queryEvents(ctx context.Context, query string, arguments ...any) ([]Event, error) {
	rows, err := records.database.QueryContext(ctx, query, arguments...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanEvents(rows)
}

func scanEvents(rows *sql.Rows) ([]Event, error) {
	events := []Event{}
	for rows.Next() {
		var event Event
		var startedAt, finishedAt int64
		if err := rows.Scan(&event.ID, &event.BackendID, &event.InstallationID, &event.Action, &event.Result, &event.Detail, &startedAt, &finishedAt); err != nil {
			return nil, err
		}
		event.StartedAt, event.FinishedAt = loadedTime(startedAt), loadedTime(finishedAt)
		events = append(events, event)
	}
	return events, rows.Err()
}
