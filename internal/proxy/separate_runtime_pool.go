package proxy

import (
	"errors"
	"sort"
	"sync"
)

const defaultSeparateRuntimeLimit = 5

var errSeparateRuntimePoolClosed = errors.New("separate runtime pool is closed")

type separateRuntimePool struct {
	mu      sync.Mutex
	limit   int
	closed  bool
	entries map[separatePoolKey]*separateRuntimeEntry
	uses    uint64
}

type separateEntryRequest struct {
	family         *backendFamily
	modelID        string
	configFilename string
	readiness      backendReadiness
	placement      separatePlacement
}

func newSeparateRuntimePool(limit int) *separateRuntimePool {
	if limit < 1 {
		limit = defaultSeparateRuntimeLimit
	}
	return &separateRuntimePool{limit: limit, entries: map[separatePoolKey]*separateRuntimeEntry{}}
}

func (pool *separateRuntimePool) reserveEntry(request separateEntryRequest) (*separateRuntimeEntry, []*separateRuntimeEntry, error) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	if pool.closed {
		return nil, nil, errSeparateRuntimePoolClosed
	}
	key := separatePoolKey{filename: request.configFilename, lane: request.placement.poolLane}
	if entry, ok := pool.entries[key]; ok {
		entry.triggers = request.placement.triggers
		entry.lastUse = pool.nextUse()
		entry.pins++
		return entry, nil, nil
	}
	evicted := pool.evictOverCapacityLocked(pool.limit-1, nil)
	mode := request.family.mode
	name := separateRuntimeEntryName(mode, key.lane, request.modelID, request.configFilename)
	backend, err := request.family.separateBackend(name, key.lane)
	if err != nil {
		return nil, evicted, err
	}
	entry := &separateRuntimeEntry{
		localID:   request.modelID,
		filename:  request.configFilename,
		mode:      mode,
		lane:      key.lane,
		readiness: request.readiness,
		runtime:   &backendRuntime{backend: backend, state: newActiveConfigState(), mode: mode, name: name},
		triggers:  request.placement.triggers,
		lastUse:   pool.nextUse(),
		pins:      1,
	}
	pool.entries[key] = entry
	return entry, evicted, nil
}

func (pool *separateRuntimePool) releasePin(entry *separateRuntimeEntry) (evicted []*separateRuntimeEntry, stillPooled bool) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	entry.pins--
	if pool.entries[entry.key()] != entry {
		return nil, false
	}
	entry.lastUse = pool.nextUse()
	return pool.evictOverCapacityLocked(pool.limit, entry), true
}

func (pool *separateRuntimePool) evictOverCapacityLocked(capacity int, keep *separateRuntimeEntry) []*separateRuntimeEntry {
	var evicted []*separateRuntimeEntry
	for len(pool.entries) > capacity {
		victim := pool.leastRecentlyUsedUnpinnedLocked(keep)
		if victim == nil {
			break
		}
		delete(pool.entries, victim.key())
		evicted = append(evicted, victim)
	}
	return evicted
}

func (pool *separateRuntimePool) leastRecentlyUsedUnpinnedLocked(keep *separateRuntimeEntry) *separateRuntimeEntry {
	var oldest *separateRuntimeEntry
	for _, entry := range pool.entries {
		if entry.pins > 0 || entry == keep {
			continue
		}
		if oldest == nil || entry.lastUse < oldest.lastUse {
			oldest = entry
		}
	}
	return oldest
}

func (pool *separateRuntimePool) removeUnpinnedWhere(matches func(*separateRuntimeEntry) bool) []*separateRuntimeEntry {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	var removed []*separateRuntimeEntry
	for key, entry := range pool.entries {
		if entry.pins == 0 && matches(entry) {
			delete(pool.entries, key)
			removed = append(removed, entry)
		}
	}
	return removed
}

func (pool *separateRuntimePool) drain() []*separateRuntimeEntry {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	pool.closed = true
	var idle []*separateRuntimeEntry
	for key, entry := range pool.entries {
		delete(pool.entries, key)
		if entry.pins == 0 {
			idle = append(idle, entry)
		}
	}
	return idle
}

func (pool *separateRuntimePool) snapshot() []*separateRuntimeEntry {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	entries := make([]*separateRuntimeEntry, 0, len(pool.entries))
	for _, entry := range pool.entries {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(left, right int) bool { return entries[left].name() < entries[right].name() })
	return entries
}

func (pool *separateRuntimePool) nextUse() uint64 {
	pool.uses++
	return pool.uses
}
