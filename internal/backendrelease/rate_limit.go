package backendrelease

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	shortestRateLimitPause = time.Minute
	longestRateLimitPause  = 24 * time.Hour
	longestGuessedPause    = time.Hour
)

type RateLimitError struct {
	Until time.Time
}

func (err *RateLimitError) Error() string {
	return fmt.Sprintf("GitHub allows no further requests from this address until %s", err.Until.UTC().Format(time.RFC3339))
}

type requestGate struct {
	turn chan struct{}
	now  func() time.Time

	mu            sync.Mutex
	closedUntil   time.Time
	guessedPauses int
}

func newRequestGate() *requestGate {
	return &requestGate{turn: make(chan struct{}, 1), now: time.Now}
}

func (gate *requestGate) enter(ctx context.Context) (leave func(), err error) {
	select {
	case gate.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	if err := gate.refusal(); err != nil {
		<-gate.turn
		return nil, err
	}
	return func() { <-gate.turn }, nil
}

func (gate *requestGate) refusal() error {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	if gate.now().Before(gate.closedUntil) {
		return &RateLimitError{Until: gate.closedUntil}
	}
	return nil
}

func (gate *requestGate) observe(response *http.Response) error {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	refused := response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusTooManyRequests
	pause, announced := announcedPause(response.Header, gate.now())
	switch {
	case announced:
		gate.guessedPauses = 0
	case refused:
		pause = guessedPause(gate.guessedPauses)
		gate.guessedPauses++
	default:
		gate.guessedPauses = 0
		return nil
	}
	gate.closedUntil = gate.now().Add(pause)
	if !refused {
		return nil
	}
	return &RateLimitError{Until: gate.closedUntil}
}

func announcedPause(header http.Header, now time.Time) (time.Duration, bool) {
	if seconds, err := strconv.ParseInt(header.Get("Retry-After"), 10, 64); err == nil {
		return withinPauseLimits(seconds), true
	}
	if header.Get("X-RateLimit-Remaining") != "0" {
		return 0, false
	}
	resetAt, err := strconv.ParseInt(header.Get("X-RateLimit-Reset"), 10, 64)
	if err != nil {
		return 0, false
	}
	return withinPauseLimits(resetAt - serverTime(header, now).Unix()), true
}

func withinPauseLimits(seconds int64) time.Duration {
	seconds = min(max(seconds, int64(shortestRateLimitPause/time.Second)), int64(longestRateLimitPause/time.Second))
	return time.Duration(seconds) * time.Second
}

func serverTime(header http.Header, fallback time.Time) time.Time {
	if announced, err := http.ParseTime(header.Get("Date")); err == nil {
		return announced
	}
	return fallback
}

func guessedPause(earlierPauses int) time.Duration {
	return min(shortestRateLimitPause<<min(earlierPauses, 10), longestGuessedPause)
}
