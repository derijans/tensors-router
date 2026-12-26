package proxy

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"tensors-router/internal/backendlaunch"
)

const defaultDrainTimeout = 15 * time.Minute

var (
	ErrBackendStillBusy = errors.New("the backend was not replaced because its running requests did not finish in time")
	ErrRouterDraining   = errors.New("the backend was not replaced because the router is shutting down")
)

type replaceableBackend interface {
	ReplaceLaunchProfile(ctx context.Context, change backendlaunch.Change) error
	LaunchDrift(ctx context.Context) (backendlaunch.Drift, error)
	RunningLaunch() (backendlaunch.Running, bool)
}

type backendReplacerDeps interface {
	sharedRuntimeForBackend(backendID string) (*backendRuntime, error)
	separateRuntimesForBackend(backendID string) []*backendRuntime
	unloadRuntimeWhile(ctx context.Context, runtime *backendRuntime, stillUnloadable func(*activeConfigState) error) error
	onRuntimeChanged()
}

type backendReplacer struct {
	deps         backendReplacerDeps
	drainTimeout time.Duration
	logger       *log.Logger
	untilDrain   context.Context
	cancelWaits  context.CancelFunc

	mu       sync.Mutex
	draining bool
	active   sync.WaitGroup
}

func newBackendReplacer(deps backendReplacerDeps, drainTimeout time.Duration, logger *log.Logger) *backendReplacer {
	untilDrain, cancelWaits := context.WithCancel(context.Background())
	return &backendReplacer{deps: deps, drainTimeout: drainTimeout, logger: logger, untilDrain: untilDrain, cancelWaits: cancelWaits}
}

func (replacer *backendReplacer) replace(ctx context.Context, backendID string, change backendlaunch.Change) error {
	runtime, err := replacer.deps.sharedRuntimeForBackend(backendID)
	if err != nil {
		return err
	}
	backend, ok := runtime.backend.(replaceableBackend)
	if !ok {
		return fmt.Errorf("backend %q cannot be replaced while the router runs", backendID)
	}
	if !replacer.begin() {
		return ErrRouterDraining
	}
	defer replacer.active.Done()

	release, err := replacer.claimWhenIdle(ctx, runtime)
	if err != nil {
		return err
	}
	err = replaceClaimed(context.WithoutCancel(ctx), backend, change, release)
	replacer.deps.onRuntimeChanged()
	replacer.logger.Printf("backend replacement finished backend=%s error=%v", backendID, err)
	replacer.unloadOutdatedSeparateRuntimes(backendID, separateRuntimesOutdatedAfter(err))
	return err
}

func replaceClaimed(ctx context.Context, backend replaceableBackend, change backendlaunch.Change, release func()) error {
	defer release()
	return backend.ReplaceLaunchProfile(ctx, change)
}

func (replacer *backendReplacer) claimWhenIdle(ctx context.Context, runtime *backendRuntime) (func(), error) {
	ctx, cancelTimeout := context.WithTimeoutCause(ctx, replacer.drainTimeout, ErrBackendStillBusy)
	defer cancelTimeout()
	ctx, cancelWait := context.WithCancelCause(ctx)
	defer cancelWait(nil)
	stopWatchingDrain := context.AfterFunc(replacer.untilDrain, func() { cancelWait(ErrRouterDraining) })
	defer stopWatchingDrain()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	release, err := lockRuntimeForBackendStop(ctx, runtime)
	if err != nil {
		return nil, context.Cause(ctx)
	}
	return release, nil
}

func (replacer *backendReplacer) begin() bool {
	replacer.mu.Lock()
	defer replacer.mu.Unlock()
	if replacer.draining {
		return false
	}
	replacer.active.Add(1)
	return true
}

func (replacer *backendReplacer) stopWaiting() {
	replacer.mu.Lock()
	defer replacer.mu.Unlock()
	replacer.draining = true
	replacer.cancelWaits()
}

func (replacer *backendReplacer) close(ctx context.Context) error {
	replacer.stopWaiting()
	finished := make(chan struct{})
	go func() {
		replacer.active.Wait()
		close(finished)
	}()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
