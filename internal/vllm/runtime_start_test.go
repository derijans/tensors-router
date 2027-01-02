package vllm

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func startingRuntime(t *testing.T, limits startLimits) (*Manager, *runtimeProcess) {
	t.Helper()
	directory, err := os.MkdirTemp("", "vrs-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	process := &runtimeProcess{
		status:   RuntimeStatus{Kind: RuntimeGeneration, Running: true, SocketPath: filepath.Join(directory, "vllm.sock")},
		logs:     newBoundedLog(maximumRuntimeLogBytes),
		activity: newStartActivity(),
	}
	manager := &Manager{runtimes: map[RuntimeKind]*runtimeProcess{RuntimeGeneration: process}, pendingLoads: map[RuntimeKind]*pendingLoad{}, startLimits: limits}
	return manager, process
}

func (process *runtimeProcess) print(line string) {
	_, _ = process.logs.Write([]byte(line))
	_, _ = process.activity.Write([]byte(line))
}

func serveHealth(t *testing.T, socketPath string) {
	t.Helper()
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Error(err)
		return
	}
	server := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusOK) })}
	t.Cleanup(func() { _ = server.Close() })
	go func() { _ = server.Serve(listener) }()
}

func TestStartThatKeepsReportingProgressOutlivesTheQuietLimit(t *testing.T) {
	limits := startLimits{quiet: 400 * time.Millisecond, total: time.Minute}
	manager, process := startingRuntime(t, limits)
	started := time.Now()
	go func() {
		for shard := 1; shard <= 12; shard++ {
			process.print(fmt.Sprintf("Loading safetensors checkpoint shards: %d/12\r", shard))
			time.Sleep(100 * time.Millisecond)
		}
		serveHealth(t, process.status.SocketPath)
	}()

	status, err := manager.waitForRuntimeSocket(context.Background(), RuntimeGeneration, process)

	if err != nil || !status.Healthy {
		t.Fatalf("a start with progress was given up: status=%#v error=%v", status, err)
	}
	if elapsed := time.Since(started); elapsed < 2*limits.quiet {
		t.Fatalf("the start took only %s, so it does not prove that the quiet limit was outlived", elapsed)
	}
}

func TestHungStartIsStoppedAlthoughItRepeatsAMessage(t *testing.T) {
	manager, process := startingRuntime(t, startLimits{quiet: 300 * time.Millisecond, total: time.Minute})
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for second := 0; ; second++ {
			select {
			case <-stop:
				return
			case <-time.After(30 * time.Millisecond):
				process.print(fmt.Sprintf("INFO 01-02 13:00:%02d [shm.py:12] No available shared memory broadcast block found\n", second%60))
			}
		}
	}()

	_, err := manager.waitForRuntimeSocket(context.Background(), RuntimeGeneration, process)

	if err == nil || !strings.Contains(err.Error(), "wrote nothing new for 300ms") || !strings.Contains(err.Error(), "No available shared memory broadcast block found") {
		t.Fatalf("hung start error = %v, want the reason and the last output", err)
	}
}

func TestStartHasATotalLimit(t *testing.T) {
	manager, process := startingRuntime(t, startLimits{quiet: time.Minute, total: 200 * time.Millisecond})

	_, err := manager.waitForRuntimeSocket(context.Background(), RuntimeGeneration, process)

	if err == nil || !strings.Contains(err.Error(), "was not ready after 200ms") {
		t.Fatalf("error = %v", err)
	}
}

func TestCrashedStartIsReportedAtOnceWithItsOutput(t *testing.T) {
	manager, process := startingRuntime(t, defaultStartLimits())
	process.status.Running, process.status.Error, process.status.Logs = false, "exit status 1", "ValueError: no kernel for this device"
	started := time.Now()

	_, err := manager.waitForRuntimeSocket(context.Background(), RuntimeGeneration, process)

	if err == nil || !strings.Contains(err.Error(), "exit status 1: ValueError: no kernel for this device") || time.Since(started) > 5*time.Second {
		t.Fatalf("after %s: %v", time.Since(started), err)
	}
}

func TestUnloadCancelsALoadThatHasNotStartedItsProcessYet(t *testing.T) {
	manager, _ := startingRuntime(t, defaultStartLimits())
	delete(manager.runtimes, RuntimeGeneration)
	loadContext, finishLoad := manager.beginLoad(context.Background(), RuntimeGeneration)
	defer finishLoad()

	if err := manager.Unload(context.Background(), RuntimeGeneration); err != nil {
		t.Fatal(err)
	}

	if !errors.Is(loadContext.Err(), context.Canceled) {
		t.Fatal("the load would still start a process after the unload")
	}
}
