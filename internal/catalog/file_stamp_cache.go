package catalog

import (
	"errors"
	"os"
	"sync"
	"time"
)

var errNotRegularFile = errors.New("not a regular file")

type fileStamp struct {
	size     int64
	modified time.Time
}

func (stamp fileStamp) matches(other fileStamp) bool {
	return stamp.size == other.size && stamp.modified.Equal(other.modified)
}

type stampedFileEntry[T any] struct {
	stamp   fileStamp
	value   T
	lastUse uint64
}

type stampedFileCache[T any] struct {
	mu       sync.Mutex
	capacity int
	entries  map[string]stampedFileEntry[T]
	read     func(path string) (T, error)
	uses     uint64
}

func newStampedFileCache[T any](capacity int, read func(path string) (T, error)) *stampedFileCache[T] {
	return &stampedFileCache[T]{capacity: capacity, entries: map[string]stampedFileEntry[T]{}, read: read}
}

func (cache *stampedFileCache[T]) value(path string) (T, error) {
	var zero T
	stamp, err := regularFileStamp(path)
	if err != nil {
		return zero, err
	}
	if value, found := cache.cachedValue(path, stamp); found {
		return value, nil
	}
	value, err := cache.read(path)
	if err != nil {
		return zero, err
	}
	cache.store(path, stamp, value)
	return value, nil
}

func regularFileStamp(path string) (fileStamp, error) {
	if path == "" {
		return fileStamp{}, errNotRegularFile
	}
	info, err := os.Stat(path)
	if err != nil {
		return fileStamp{}, err
	}
	if !info.Mode().IsRegular() {
		return fileStamp{}, errNotRegularFile
	}
	return fileStamp{size: info.Size(), modified: info.ModTime()}, nil
}

func (cache *stampedFileCache[T]) cachedValue(path string, stamp fileStamp) (T, bool) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	entry, found := cache.entries[path]
	if !found || !entry.stamp.matches(stamp) {
		var zero T
		return zero, false
	}
	cache.uses++
	entry.lastUse = cache.uses
	cache.entries[path] = entry
	return entry.value, true
}

func (cache *stampedFileCache[T]) store(path string, stamp fileStamp, value T) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	cache.uses++
	cache.entries[path] = stampedFileEntry[T]{stamp: stamp, value: value, lastUse: cache.uses}
	for len(cache.entries) > cache.capacity {
		cache.evictLeastRecentlyUsedLocked()
	}
}

func (cache *stampedFileCache[T]) evictLeastRecentlyUsedLocked() {
	var oldestPath string
	var oldest uint64
	for path, entry := range cache.entries {
		if oldestPath == "" || entry.lastUse < oldest {
			oldestPath, oldest = path, entry.lastUse
		}
	}
	delete(cache.entries, oldestPath)
}
