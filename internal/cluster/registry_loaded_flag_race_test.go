package cluster

import (
	"sync"
	"testing"
)

func TestRegistryUpdateNodeFromPollAndPushConcurrently(t *testing.T) {
	const updatesPerPath = 200
	registry := NewRegistry(RoleMaster, "master", "http://master")
	loadedModel := testModel("d1-b", "slave-a", "mhash", "chash", SourceSlave)
	loadedModel.Loaded = true
	slaveSnapshot := func() Snapshot {
		return Snapshot{ProtocolVersion: ProtocolVersion, NodeID: "slave-a", NodeURL: "http://slave-a", Models: []Model{loadedModel}}
	}

	var writers sync.WaitGroup
	updateErrors := make(chan error, 2*updatesPerPath)
	applyUpdates := func() {
		defer writers.Done()
		for range updatesPerPath {
			if err := registry.UpdateNode(slaveSnapshot()); err != nil {
				updateErrors <- err
			}
		}
	}
	writers.Add(2)
	go applyUpdates()
	go applyUpdates()

	stopReading := make(chan struct{})
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			select {
			case <-stopReading:
				return
			default:
				_ = registry.Models()
			}
		}
	}()
	writers.Wait()
	close(stopReading)
	<-readerDone
	close(updateErrors)
	for err := range updateErrors {
		t.Fatalf("concurrent update failed: %v", err)
	}

	models := registry.Models()
	if len(models) != 1 || !models[0].Loaded {
		t.Fatalf("loaded flag lost after concurrent poll and push updates: %#v", models)
	}
}
