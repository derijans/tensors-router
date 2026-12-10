package proxy

import (
	"strings"
	"sync"
	"testing"
	"time"
)

const gatedStartTimeout = 5 * time.Second

type recordingSeparateFactory struct {
	t        *testing.T
	mu       sync.Mutex
	gates    map[string]chan struct{}
	backends []*pooledBackend
}

func (factory *recordingSeparateFactory) build(name string, lane SeparatePoolLane) (Backend, error) {
	factory.mu.Lock()
	defer factory.mu.Unlock()
	backend := &pooledBackend{servingBackend: newServingBackend(factory.t), name: name, lane: lane}
	for modelID, gate := range factory.gates {
		if strings.Contains(name, "-"+modelID) {
			backend.startGate = gate
			backend.startEntered = make(chan struct{})
		}
	}
	factory.backends = append(factory.backends, backend)
	return backend, nil
}

func (factory *recordingSeparateFactory) gate(modelID string) chan struct{} {
	gate := make(chan struct{})
	factory.mu.Lock()
	factory.gates[modelID] = gate
	factory.mu.Unlock()
	factory.t.Cleanup(func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
	})
	return gate
}

func (factory *recordingSeparateFactory) built() []*pooledBackend {
	factory.mu.Lock()
	defer factory.mu.Unlock()
	return append([]*pooledBackend{}, factory.backends...)
}

func (factory *recordingSeparateFactory) builtFor(modelID string) []*pooledBackend {
	var matching []*pooledBackend
	for _, backend := range factory.built() {
		if strings.Contains(backend.name, "-"+modelID) {
			matching = append(matching, backend)
		}
	}
	return matching
}

func (factory *recordingSeparateFactory) onlyBuiltFor(modelID string) *pooledBackend {
	factory.t.Helper()
	matching := factory.builtFor(modelID)
	if len(matching) != 1 {
		factory.t.Fatalf("%d separate backends built for %q, want 1 (all built: %v)", len(matching), modelID, factory.builtNames())
	}
	return matching[0]
}

func (factory *recordingSeparateFactory) builtNames() []string {
	var names []string
	for _, backend := range factory.built() {
		names = append(names, backend.name+"("+string(backend.lane)+")")
	}
	return names
}

func (factory *recordingSeparateFactory) awaitStartEntered(modelID string) *pooledBackend {
	factory.t.Helper()
	deadline := time.After(gatedStartTimeout)
	for {
		for _, backend := range factory.builtFor(modelID) {
			if backend.startEntered != nil {
				select {
				case <-backend.startEntered:
					return backend
				case <-deadline:
					factory.t.Fatalf("%s never entered its separate Start", modelID)
				}
			}
		}
		select {
		case <-deadline:
			factory.t.Fatalf("%s never reached a separate pool Start; built: %v", modelID, factory.builtNames())
		case <-time.After(time.Millisecond):
		}
	}
}
