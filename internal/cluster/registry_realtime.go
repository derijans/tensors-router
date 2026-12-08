package cluster

import "sort"

func (registry *Registry) RealtimeModel(publicID string) (Model, bool) {
	registry.mu.Lock()
	defer registry.mu.Unlock()

	replicas := registry.realtimeReplicasLocked(publicID)
	if len(replicas) == 0 {
		return Model{}, false
	}
	return replicas[0], true
}

func (registry *Registry) AcquireRealtime(publicID string, localHealthy bool) (Route, func(), bool) {
	registry.mu.Lock()
	route, ok := registry.selectRouteLocked(publicID, registry.realtimeReplicasLocked(publicID), localHealthy, RouteLaneText)
	if !ok {
		registry.mu.Unlock()
		return Route{}, func() {}, false
	}
	return registry.acquireRouteLocked(route)
}

func (registry *Registry) realtimeReplicasLocked(publicID string) []Model {
	replicas := make([]Model, 0)
	for _, model := range registry.view {
		if !model.Disabled && model.PublicID == publicID && model.Capabilities.ServesRealtime() {
			replicas = append(replicas, model)
		}
	}
	sort.Slice(replicas, func(left, right int) bool {
		return routeSortKey(replicas[left]) < routeSortKey(replicas[right])
	})
	return replicas
}
