package vllm

import (
	"context"
	"log"
	"time"
)

const (
	deviceCheckTimeout     = 2 * time.Minute
	deviceCheckMinimumWait = time.Minute
)

type deviceCheck struct {
	running    bool
	finishedAt time.Time
}

var deviceFiles = map[string]string{"cuda": "/dev/nvidiactl", "rocm": "/dev/kfd"}

func (detector SystemDetector) DevicePresent(device string) bool {
	path, needsFile := deviceFiles[device]
	if !needsFile {
		return true
	}
	if detector.deviceExists != nil {
		return detector.deviceExists(path)
	}
	return regularOrDeviceExists(path)
}

func (tester CommandSmokeTester) DeviceUsable(ctx context.Context, profileID string, environmentPath string) bool {
	checkContext, cancel := context.WithTimeout(ctx, deviceCheckTimeout)
	defer cancel()
	report, err := tester.torchReport(checkContext, profileID, environmentPath, torchDeviceProbe)
	if err != nil {
		log.Printf("vLLM %s packages could not ask for a GPU: %v", profileID, sanitizeError(err))
		return false
	}
	return report.Available
}

func (active activeEnvironment) runsOnGPU() bool {
	return active.Path != "" && active.Device != "" && active.Device != "cpu"
}

func (manager *Manager) noticeDeviceLocked() {
	if !manager.active.runsOnGPU() {
		return
	}
	present := manager.options.Detector.DevicePresent(manager.active.Device)
	appeared := present && manager.active.DeviceMissing
	manager.active.DeviceMissing = !present
	if !present {
		manager.active.DeviceUnusable = false
	}
	if appeared {
		manager.checkDeviceInBackgroundLocked()
	}
}

func (manager *Manager) checkDeviceAtStart() {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	manager.noticeDeviceLocked()
	manager.checkPresentDeviceLocked()
}

func (manager *Manager) checkDeviceOnRequest() activeEnvironment {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	manager.noticeDeviceLocked()
	if manager.now().Sub(manager.deviceCheck.finishedAt) >= deviceCheckMinimumWait {
		manager.checkPresentDeviceLocked()
	}
	return manager.active
}

func (manager *Manager) checkPresentDeviceLocked() {
	if manager.active.runsOnGPU() && !manager.active.DeviceMissing {
		manager.checkDeviceInBackgroundLocked()
	}
}

func (manager *Manager) checkDeviceInBackgroundLocked() {
	if manager.closed || manager.deviceCheck.running {
		return
	}
	manager.deviceCheck.running = true
	checked := manager.active
	releaseEnvironment := manager.leaseEnvironmentLocked(checked.Path)
	manager.workers.Add(1)
	go func() {
		defer manager.workers.Done()
		defer manager.removeUnusedEnvironments()
		defer releaseEnvironment()
		usable := manager.options.SmokeTester.DeviceUsable(manager.background, checked.ProfileID, checked.Path)
		manager.recordDeviceCheck(checked.Path, usable)
	}()
}

func (manager *Manager) recordDeviceCheck(environmentPath string, usable bool) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	manager.deviceCheck = deviceCheck{finishedAt: manager.now()}
	if manager.background.Err() != nil || manager.active.Path != environmentPath || manager.active.DeviceMissing || manager.active.DeviceUnusable == !usable {
		return
	}
	manager.active.DeviceUnusable = !usable
	log.Printf("vLLM can use the %s device: %t", manager.active.Device, usable)
	if err := writeJSONAtomic(manager.activePath(), manager.active, 0o600); err != nil {
		log.Printf("vLLM device state could not be stored: %v", sanitizeError(err))
	}
}
