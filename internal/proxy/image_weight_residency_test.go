package proxy

import (
	"sync"
	"testing"
	"time"
)

const testResidencyTTL = 30 * time.Second

type manualResidencyTimer struct {
	duration time.Duration
	fire     func()
	stopped  bool
}

func (timer *manualResidencyTimer) Stop() bool {
	wasActive := !timer.stopped
	timer.stopped = true
	return wasActive
}

type manualResidencyClock struct {
	mu     sync.Mutex
	timers []*manualResidencyTimer
}

func (clock *manualResidencyClock) afterFunc(duration time.Duration, fire func()) weightResidencyTimer {
	clock.mu.Lock()
	defer clock.mu.Unlock()
	timer := &manualResidencyTimer{duration: duration, fire: fire}
	clock.timers = append(clock.timers, timer)
	return timer
}

func (clock *manualResidencyClock) last(t *testing.T) *manualResidencyTimer {
	t.Helper()
	clock.mu.Lock()
	defer clock.mu.Unlock()
	if len(clock.timers) == 0 {
		t.Fatal("no weight residency timer was armed")
	}
	return clock.timers[len(clock.timers)-1]
}

func (clock *manualResidencyClock) count() int {
	clock.mu.Lock()
	defer clock.mu.Unlock()
	return len(clock.timers)
}

type fixedResidencyTTL struct {
	filename string
	ttl      time.Duration
}

func (fixed fixedResidencyTTL) imageWeightResidencyTTL(filename string) (time.Duration, bool) {
	return fixed.ttl, filename == fixed.filename
}

func (fixed fixedResidencyTTL) idleImageRuntime(state *activeConfigState) (idleRuntimeSnapshot, bool) {
	return idleImageRuntimeOf(state)
}

func (fixed fixedResidencyTTL) releaseIdleImageWeights(state *activeConfigState, idle idleRuntimeSnapshot) {
	releaseIdleImageWeights(state, idle)
}

func newWeightResidencyFixture(t *testing.T) (*Service, *activeConfigState, *manualResidencyClock) {
	t.Helper()
	clock := &manualResidencyClock{}
	residency := newImageWeightResidency(fixedResidencyTTL{filename: "image.kcpps", ttl: testResidencyTTL})
	residency.afterFunc = clock.afterFunc
	state := newActiveConfigState()
	state.filename = "image.kcpps"
	state.physicalFilename = "image.kcpps"
	state.physicalReadiness = readinessImage
	state.memoryLoadedMB, state.vramLoadedMB, state.ramLoadedMB = 6144, 6144, 2048
	return &Service{weightResidency: residency}, state, clock
}

func acquireTestLease(service *Service, state *activeConfigState) func() {
	state.mu.Lock()
	defer state.mu.Unlock()
	return service.addRuntimeLeaseLocked(state, "image", false)
}

func footprintOf(state *activeConfigState) (int64, int64, int64) {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.residentFootprintLocked()
}

func weightsReleasedOf(state *activeConfigState) bool {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.weightsReleased
}

func TestIdleImageRuntimeReportsNoFootprintAfterResidencyTTL(t *testing.T) {
	service, state, clock := newWeightResidencyFixture(t)
	acquireTestLease(service, state)()
	timer := clock.last(t)
	if timer.duration != testResidencyTTL {
		t.Fatalf("timer armed for %s, want the configured %s", timer.duration, testResidencyTTL)
	}
	timer.fire()
	if !weightsReleasedOf(state) {
		t.Fatal("weights were not marked released after the residency TTL")
	}
	if memory, vram, ram := footprintOf(state); memory != 0 || vram != 0 || ram != 0 {
		t.Fatalf("released runtime still reports footprint memory=%d vram=%d ram=%d", memory, vram, ram)
	}
}

func TestRequestBeforeResidencyTTLCancelsRelease(t *testing.T) {
	service, state, clock := newWeightResidencyFixture(t)
	acquireTestLease(service, state)()
	timer := clock.last(t)
	release := acquireTestLease(service, state)
	if !timer.stopped {
		t.Fatal("a new request did not stop the pending weight release")
	}
	timer.fire()
	if weightsReleasedOf(state) {
		t.Fatal("weights were marked released while a request held the runtime")
	}
	release()
}

func TestRuntimeSwitchBeforeResidencyTTLIgnoresExpiry(t *testing.T) {
	service, state, clock := newWeightResidencyFixture(t)
	acquireTestLease(service, state)()
	state.mu.Lock()
	state.generation++
	state.mu.Unlock()
	clock.last(t).fire()
	if weightsReleasedOf(state) {
		t.Fatal("an expiry armed for the previous generation released the new generation's weights")
	}
}

func TestNextAcquireClearsReleasedWeights(t *testing.T) {
	service, state, clock := newWeightResidencyFixture(t)
	acquireTestLease(service, state)()
	clock.last(t).fire()
	release := acquireTestLease(service, state)
	defer release()
	if weightsReleasedOf(state) {
		t.Fatal("the next request did not clear the released-weights flag")
	}
	if memory, vram, ram := footprintOf(state); memory != 6144 || vram != 6144 || ram != 2048 {
		t.Fatalf("reloaded runtime footprint memory=%d vram=%d ram=%d, want the measured load", memory, vram, ram)
	}
}

func TestWeightResidencyIgnoresRuntimesWithoutTTL(t *testing.T) {
	service, state, clock := newWeightResidencyFixture(t)
	state.filename = "other.kcpps"
	acquireTestLease(service, state)()
	if clock.count() != 0 {
		t.Fatal("a runtime whose config sets no residency TTL armed a release")
	}
}

func TestWeightResidencyIgnoresTextRuntimes(t *testing.T) {
	service, state, clock := newWeightResidencyFixture(t)
	state.physicalReadiness = readinessText
	acquireTestLease(service, state)()
	if clock.count() != 0 {
		t.Fatal("a text runtime armed an image weight release")
	}
}

func TestWeightResidencyUnderConcurrentRequests(t *testing.T) {
	residency := newImageWeightResidency(fixedResidencyTTL{filename: "image.kcpps", ttl: time.Microsecond})
	service := &Service{weightResidency: residency}
	state := newActiveConfigState()
	state.filename, state.physicalFilename, state.physicalReadiness = "image.kcpps", "image.kcpps", readinessImage
	var requests sync.WaitGroup
	for range 16 {
		requests.Go(func() {
			for range 200 {
				release := acquireTestLease(service, state)
				if weightsReleasedOf(state) {
					t.Error("a request observed released weights while it held the runtime")
				}
				release()
			}
		})
	}
	requests.Wait()
	residency.close()
}
