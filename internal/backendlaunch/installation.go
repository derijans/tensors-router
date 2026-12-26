package backendlaunch

import (
	"fmt"
	"sync"
)

type Installation struct {
	ID         string
	BinaryPath string
}

type NotInstalledError struct {
	BackendName string
}

func (err *NotInstalledError) Error() string {
	return fmt.Sprintf("no %s backend is installed on this node", err.BackendName)
}

type Selection struct {
	mu      sync.RWMutex
	current choice
}

type choice struct {
	installation Installation
	withheld     error
}

func NewSelection(backendName string) *Selection {
	return &Selection{current: choice{withheld: &NotInstalledError{BackendName: backendName}}}
}

func (selection *Selection) Current() (Installation, error) {
	selection.mu.RLock()
	defer selection.mu.RUnlock()
	return selection.current.installation, selection.current.withheld
}

func (selection *Selection) Select(installation Installation) (selectPreviousAgain func()) {
	previous := selection.replace(choice{installation: installation})
	return func() { selection.replace(previous) }
}

func (selection *Selection) Withhold(reason error) {
	selection.replace(choice{withheld: reason})
}

func (selection *Selection) replace(next choice) (previous choice) {
	selection.mu.Lock()
	defer selection.mu.Unlock()
	previous, selection.current = selection.current, next
	return previous
}
