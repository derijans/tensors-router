package proxy

import (
	"sync"
	"time"
)

func beginRuntimeSwitchLocked(state *activeConfigState, borrowed bool) {
	state.switching = true
	state.switchingForBorrowed = borrowed
}

func endRuntimeSwitchLocked(state *activeConfigState) {
	if !state.switchingForBorrowed {
		state.ownIdleSince = time.Now()
	}
	state.idleSince = time.Now()
	state.switching = false
	state.switchingForBorrowed = false
}

func (service *Service) addRuntimeLeaseLocked(state *activeConfigState, modelID string, borrowed bool) func() {
	state.users++
	if borrowed {
		state.borrowedUsers++
	}
	state.weightsReleased = false
	service.weightResidency.runtimeAcquired(state)
	leaseTag := service.nextRuntimeLease.Add(1)
	state.leases[leaseTag] = runtimeLease{modelID: modelID, borrowed: borrowed, since: time.Now()}
	release := releaseActiveConfigLeaseOnce(state, leaseTag, borrowed)
	return sync.OnceFunc(func() {
		release()
		service.weightResidency.runtimeReleased(state)
	})
}

func (state *activeConfigState) busyWithOwnWorkLocked() bool {
	return state.users-state.borrowedUsers > 0 || state.switching && !state.switchingForBorrowed
}
