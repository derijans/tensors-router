package vllm

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

func (manager *Manager) environmentsDirectory() string {
	return filepath.Join(manager.dataDir, "environments")
}

func (manager *Manager) newEnvironmentPath(environmentID string) string {
	return filepath.Join(manager.environmentsDirectory(), environmentID+"-"+uuid.NewString()[:8])
}

func (manager *Manager) leaseEnvironment(path string) func() {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	return manager.leaseEnvironmentLocked(path)
}

func (manager *Manager) leaseEnvironmentLocked(path string) func() {
	manager.environmentLeases[path]++
	return func() {
		manager.mu.Lock()
		defer manager.mu.Unlock()
		manager.environmentLeases[path]--
		if manager.environmentLeases[path] <= 0 {
			delete(manager.environmentLeases, path)
		}
	}
}

func (manager *Manager) removeUnusedEnvironmentsInBackground() {
	manager.mu.Lock()
	if manager.closed {
		manager.mu.Unlock()
		return
	}
	manager.workers.Add(1)
	manager.mu.Unlock()
	go func() {
		defer manager.workers.Done()
		manager.removeUnusedEnvironments()
	}()
}

func (manager *Manager) removeUnusedEnvironments() {
	unused, err := manager.retireUnusedEnvironments()
	if err != nil {
		log.Printf("vLLM environments could not be cleaned up: %v", err)
	}
	for _, path := range unused {
		if err := os.RemoveAll(path); err != nil {
			log.Printf("unused vLLM environment %q could not be removed: %v", filepath.Base(path), err)
		}
	}
}

func (manager *Manager) retireUnusedEnvironments() ([]string, error) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	if manager.active.Path == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(manager.environmentsDirectory())
	if err != nil {
		return nil, err
	}
	unused := make([]string, 0, len(entries))
	for _, entry := range entries {
		path := filepath.Join(manager.environmentsDirectory(), entry.Name())
		if !entry.IsDir() || path == manager.active.Path || manager.environmentLeases[path] > 0 {
			continue
		}
		unused = append(unused, path)
	}
	return unused, nil
}

func promoteEnvironment(stagePath string, finalPath string) error {
	if _, err := os.Lstat(finalPath); err == nil {
		return fmt.Errorf("vLLM environment destination already exists")
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := pointInterpreterAtFinalPath(stagePath, finalPath); err != nil {
		return fmt.Errorf("prepare vLLM interpreter for promotion: %w", err)
	}
	if err := os.Rename(stagePath, finalPath); err != nil {
		return fmt.Errorf("atomically promote vLLM environment: %w", err)
	}
	return syncDirectory(filepath.Dir(finalPath))
}
