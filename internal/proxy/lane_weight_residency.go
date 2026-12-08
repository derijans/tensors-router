package proxy

func (state *activeConfigState) residentFootprintLocked() (memoryMB int64, vramMB int64, ramMB int64) {
	if state.weightsReleased {
		return 0, 0, 0
	}
	return state.memoryLoadedMB, state.vramLoadedMB, state.ramLoadedMB
}

func idleImageRuntimeOf(state *activeConfigState) (idleRuntimeSnapshot, bool) {
	state.mu.Lock()
	defer state.mu.Unlock()
	snapshot := idleRuntimeSnapshot{filename: state.filename, generation: state.generation, idleSince: state.idleSince}
	return snapshot, idleImageRuntimeMatchesLocked(state, snapshot)
}

func releaseIdleImageWeights(state *activeConfigState, idle idleRuntimeSnapshot) {
	state.mu.Lock()
	defer state.mu.Unlock()
	if idleImageRuntimeMatchesLocked(state, idle) {
		state.weightsReleased = true
	}
}

func idleImageRuntimeMatchesLocked(state *activeConfigState, idle idleRuntimeSnapshot) bool {
	return state.users == 0 && !state.switching && state.physicalReadiness == readinessImage &&
		state.filename != "" && state.filename == idle.filename &&
		state.generation == idle.generation && state.idleSince.Equal(idle.idleSince)
}
