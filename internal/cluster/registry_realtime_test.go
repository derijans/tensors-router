package cluster

import (
	"testing"

	"tensors-router/internal/catalog"
)

func TestRegistryAcquiresRealtimeOnlyFromNodesThatAdvertiseIt(t *testing.T) {
	registry := NewRegistry(RoleMaster, "master", "http://master")
	current := testModel("lfm3-audio", "slave-new", "hash", "config", SourceSlave)
	current.Capabilities.Voice = &catalog.VoiceCapabilities{Realtime: true}
	older := testModel("lfm3-audio", "slave-old", "hash", "config", SourceSlave)
	for _, snapshot := range []Snapshot{
		{ProtocolVersion: ProtocolVersion, NodeID: "slave-new", NodeURL: "http://slave-new", Models: []Model{current}},
		{ProtocolVersion: ProtocolVersion, NodeID: "slave-old", NodeURL: "http://slave-old", Models: []Model{older}},
	} {
		if err := registry.UpdateNode(snapshot); err != nil {
			t.Fatal(err)
		}
	}

	if _, ok := registry.RealtimeModel("lfm3-audio"); !ok {
		t.Fatal("realtime model advertised by slave-new was not found")
	}
	for attempt := 0; attempt < 4; attempt++ {
		route, release, ok := registry.AcquireRealtime("lfm3-audio", false)
		if !ok || route.NodeID != "slave-new" || !route.Remote || route.Lane != RouteLaneText {
			t.Fatalf("attempt %d: realtime route %#v ok=%t, want the remote text route on slave-new", attempt, route, ok)
		}
		release()
	}
}

func TestRegistryHasNoRealtimeModelWithoutAdvertisingNode(t *testing.T) {
	registry := NewRegistry(RoleMaster, "master", "http://master")
	older := testModel("lfm3-audio", "slave-old", "hash", "config", SourceSlave)
	if err := registry.UpdateNode(Snapshot{ProtocolVersion: ProtocolVersion, NodeID: "slave-old", NodeURL: "http://slave-old", Models: []Model{older}}); err != nil {
		t.Fatal(err)
	}

	if _, ok := registry.RealtimeModel("lfm3-audio"); ok {
		t.Fatal("a node that does not advertise realtime was offered as a realtime model")
	}
	if _, _, ok := registry.AcquireRealtime("lfm3-audio", false); ok {
		t.Fatal("a node that does not advertise realtime was chosen for a realtime session")
	}
}
