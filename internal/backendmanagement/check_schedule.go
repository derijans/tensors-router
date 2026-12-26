package backendmanagement

import (
	"context"
	"math/rand/v2"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
)

const (
	scheduleStep         = time.Minute
	retryAfterFailure    = time.Hour
	delayShareOfInterval = 10
	longestRandomDelay   = time.Hour
)

type checkSchedule struct {
	started time.Time
	random  func() float64
	delays  map[string]float64
}

func newCheckSchedule(started time.Time) *checkSchedule {
	return &checkSchedule{started: started, random: rand.Float64, delays: map[string]float64{}}
}

func (schedule *checkSchedule) isDue(source backendinventory.Source, previous backendinventory.UpdateCheck, now time.Time) bool {
	if source.Kind != backendinventory.SourceOfficial {
		return false
	}
	return !now.Before(schedule.dueAt(source, previous, now))
}

func (schedule *checkSchedule) dueAt(source backendinventory.Source, previous backendinventory.UpdateCheck, now time.Time) time.Time {
	due := latest(schedule.started, source.ChangedAt)
	switch {
	case previous.CheckedAt.IsZero() || previous.CheckedAt.After(now):
	case previous.Error != "":
		due = latest(due, previous.CheckedAt.Add(min(retryAfterFailure, source.CheckInterval)), previous.RetryAt)
	default:
		due = latest(due, previous.CheckedAt.Add(source.CheckInterval))
	}
	return due.Add(schedule.randomDelay(source))
}

func (schedule *checkSchedule) randomDelay(source backendinventory.Source) time.Duration {
	share, drawn := schedule.delays[source.BackendID]
	if !drawn {
		share = schedule.random()
		schedule.delays[source.BackendID] = share
	}
	return time.Duration(share * float64(min(source.CheckInterval/delayShareOfInterval, longestRandomDelay)))
}

func (schedule *checkSchedule) finished(backendID string) {
	delete(schedule.delays, backendID)
}

func latest(times ...time.Time) time.Time {
	newest := times[0]
	for _, candidate := range times[1:] {
		if candidate.After(newest) {
			newest = candidate
		}
	}
	return newest
}

func (manager *Manager) StartUpdateChecks() {
	ctx, finished, err := manager.operations.join(context.Background())
	if err != nil {
		return
	}
	go func() {
		defer finished()
		manager.repeatUpdateChecks(ctx, newCheckSchedule(manager.now()))
	}()
}

func (manager *Manager) repeatUpdateChecks(ctx context.Context, schedule *checkSchedule) {
	step := time.NewTicker(scheduleStep)
	defer step.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-step.C:
			manager.runDueChecks(ctx, schedule)
		}
	}
}

func (manager *Manager) runDueChecks(ctx context.Context, schedule *checkSchedule) {
	if manager.requireEnabled() != nil {
		return
	}
	for _, kind := range backendkind.All() {
		due, err := manager.checkIsDue(ctx, schedule, kind.ID)
		if err == nil && due {
			_, err = manager.CheckForUpdate(ctx, kind.ID)
			schedule.finished(kind.ID)
		}
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			manager.logger.Printf("scheduled backend update check failed backend=%s error=%v", kind.ID, err)
		}
	}
}

func (manager *Manager) checkIsDue(ctx context.Context, schedule *checkSchedule, backendID string) (bool, error) {
	records := manager.inventory.Read()
	source, err := records.Source(ctx, backendID)
	if err != nil {
		return false, err
	}
	previous, err := records.UpdateCheck(ctx, backendID)
	if err != nil {
		return false, err
	}
	return schedule.isDue(source, previous, manager.now()), nil
}
