package vllm

import "context"

func (manager *Manager) State(context.Context) State {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	manager.noticeDeviceLocked()
	state := manager.active.state()
	if manager.job.JobID == "" {
		return state
	}
	state.LaunchOptions = manager.launchOptions
	manager.job.describe(&state)
	return state
}

func (active activeEnvironment) state() State {
	if active.Path == "" {
		return State{LifecycleState: LifecycleNeedsInit}
	}
	return State{
		LifecycleState:        LifecycleReady,
		SelectedProfile:       active.ProfileID,
		RuntimeVersion:        active.VLLMVersion,
		ManifestTrust:         active.ManifestTrust,
		InstallDevice:         active.Device,
		InstallDeviceMissing:  active.DeviceMissing,
		InstallDeviceUnusable: active.DeviceUnusable,
		InstallProof:          active.proof(),
		GGUFPluginVersion:     active.GGUFPlugin.Version,
		GGUFPluginError:       active.GGUFPlugin.Error,
	}
}

func (job InitializationJob) describe(state *State) {
	state.DetectedProfile = job.DetectedProfile
	state.InitializationJobID = job.JobID
	state.InitializationPhase = job.Phase
	state.InitializationBytes = job.CompletedBytes
	state.InitializationTotalBytes = job.TotalBytes
	state.Retryable = job.Retryable
	if job.State == JobFailed && state.LifecycleState == LifecycleReady {
		state.LastInstallError = job.Error
		return
	}
	state.Error = job.Error
	if state.SelectedProfile == "" || job.inProgress() {
		state.SelectedProfile = job.SelectedProfile
	}
	if state.ManifestTrust == "" || job.inProgress() {
		state.ManifestTrust = job.ManifestTrust
	}
	switch {
	case job.inProgress():
		state.LifecycleState = LifecycleInitializing
	case job.State == JobFailed:
		state.LifecycleState = LifecycleFailed
	}
}

func (job InitializationJob) inProgress() bool {
	return job.State == JobQueued || job.State == JobRunning
}
