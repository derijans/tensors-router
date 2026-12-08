package proxy

import (
	"sync"
	"time"
)

type weightResidencyDeps interface {
	imageWeightResidencyTTL(filename string) (time.Duration, bool)
	idleImageRuntime(state *activeConfigState) (idleRuntimeSnapshot, bool)
	releaseIdleImageWeights(state *activeConfigState, idle idleRuntimeSnapshot)
}

type weightResidencyTimer interface {
	Stop() bool
}

type pendingWeightRelease struct {
	timer weightResidencyTimer
	idle  idleRuntimeSnapshot
}

type imageWeightResidency struct {
	deps      weightResidencyDeps
	afterFunc func(time.Duration, func()) weightResidencyTimer

	mu      sync.Mutex
	pending map[*activeConfigState]pendingWeightRelease
}

func newImageWeightResidency(deps weightResidencyDeps) *imageWeightResidency {
	return &imageWeightResidency{
		deps:      deps,
		afterFunc: systemAfterFunc,
		pending:   map[*activeConfigState]pendingWeightRelease{},
	}
}

func systemAfterFunc(duration time.Duration, fire func()) weightResidencyTimer {
	return time.AfterFunc(duration, fire)
}

func (residency *imageWeightResidency) runtimeReleased(state *activeConfigState) {
	idle, ok := residency.deps.idleImageRuntime(state)
	if !ok {
		return
	}
	ttl, ok := residency.deps.imageWeightResidencyTTL(idle.filename)
	if !ok {
		return
	}
	residency.mu.Lock()
	defer residency.mu.Unlock()
	residency.cancelLocked(state)
	timer := residency.afterFunc(ttl, func() { residency.expire(state, idle) })
	residency.pending[state] = pendingWeightRelease{timer: timer, idle: idle}
}

func (residency *imageWeightResidency) runtimeAcquired(state *activeConfigState) {
	residency.mu.Lock()
	defer residency.mu.Unlock()
	residency.cancelLocked(state)
}

func (residency *imageWeightResidency) expire(state *activeConfigState, idle idleRuntimeSnapshot) {
	residency.mu.Lock()
	if pending, ok := residency.pending[state]; ok && pending.idle == idle {
		delete(residency.pending, state)
	}
	residency.mu.Unlock()
	residency.deps.releaseIdleImageWeights(state, idle)
}

func (residency *imageWeightResidency) cancelLocked(state *activeConfigState) {
	if pending, ok := residency.pending[state]; ok {
		pending.timer.Stop()
		delete(residency.pending, state)
	}
}

func (residency *imageWeightResidency) close() {
	residency.mu.Lock()
	defer residency.mu.Unlock()
	for state := range residency.pending {
		residency.cancelLocked(state)
	}
}
