package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"tensors-router/internal/atomicfile"
	"tensors-router/internal/modelassets"
)

type HashStore struct {
	path       string
	mu         sync.Mutex
	flushMu    sync.Mutex
	cache      hashCache
	seen       map[string]struct{}
	dirty      bool
	revision   uint64
	flushDelay time.Duration
	flushTimer *time.Timer
	persist    func(hashCache) error
	knownHash  func(string) (string, bool)
}

const defaultHashFlushDelay = 500 * time.Millisecond

type hashCache struct {
	Version int                         `json:"version"`
	Files   map[string]cachedFileRecord `json:"files"`
}

type cachedFileRecord struct {
	Size        int64  `json:"size"`
	ModTimeNano int64  `json:"mod_time_nano"`
	Hash        string `json:"hash"`
}

var pathValueKeys = map[string]struct{}{
	"model":             {},
	"model_param":       {},
	"lora":              {},
	"preloadstory":      {},
	"savedatafile":      {},
	"mmproj":            {},
	"draftmodel":        {},
	"shard":             {},
	"sdmodel":           {},
	"sdupscaler":        {},
	"sdvae":             {},
	"sdaudiovae":        {},
	"sdt5xxl":           {},
	"sdclip1":           {},
	"sdclip2":           {},
	"sdclipl":           {},
	"sdclipg":           {},
	"sdphotomaker":      {},
	"sdlora":            {},
	"whispermodel":      {},
	"transcribemodel":   {},
	"transcribealigner": {},
	"ttsmodel":          {},
	"ttswavtokenizer":   {},
	"ttsdir":            {},
	"musicllm":          {},
	"musicembeddings":   {},
	"musicdiffusion":    {},
	"musicvae":          {},
	"embeddingsmodel":   {},
	"admindir":          {},
	"downloaddir":       {},
	"mcpfile":           {},
	"baseconfig":        {},
}

func NewHashStore(storeDir string) (*HashStore, error) {
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		return nil, err
	}
	store := &HashStore{
		path:       filepath.Join(storeDir, "hash-cache.json"),
		flushDelay: defaultHashFlushDelay,
		cache: hashCache{
			Version: 1,
			Files:   map[string]cachedFileRecord{},
		},
		seen: map[string]struct{}{},
	}
	store.persist = store.persistCache
	content, err := os.ReadFile(store.path)
	if err == nil {
		var loaded hashCache
		if json.Unmarshal(content, &loaded) == nil && loaded.Files != nil {
			store.cache = loaded
		}
	}
	return store, nil
}

func (store *HashStore) StartScan() {
	store.mu.Lock()
	store.seen = map[string]struct{}{}
	store.mu.Unlock()
}

func (store *HashStore) FinishScan() {
	store.mu.Lock()
	changed := false
	for path := range store.cache.Files {
		if _, ok := store.seen[path]; !ok {
			delete(store.cache.Files, path)
			changed = true
		}
	}
	if changed {
		store.markDirtyLocked()
	}
	store.mu.Unlock()
}

func (store *HashStore) Save() error {
	return store.Flush()
}

func (store *HashStore) Flush() error {
	if store == nil {
		return nil
	}
	store.flushMu.Lock()
	defer store.flushMu.Unlock()
	store.mu.Lock()
	if store.flushTimer != nil {
		store.flushTimer.Stop()
		store.flushTimer = nil
	}
	if !store.dirty {
		store.mu.Unlock()
		return nil
	}
	cache := cloneHashCache(store.cache)
	revision := store.revision
	store.mu.Unlock()

	if err := store.persist(cache); err != nil {
		return err
	}

	store.mu.Lock()
	if store.revision == revision {
		store.dirty = false
	}
	if store.dirty {
		store.scheduleFlushLocked()
	}
	store.mu.Unlock()
	return nil
}

func (store *HashStore) Close() error {
	return store.Flush()
}

func (store *HashStore) persistCache(cache hashCache) error {
	content, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(store.path, content, 0o644)
}

func (store *HashStore) markDirtyLocked() {
	store.dirty = true
	store.revision++
	store.scheduleFlushLocked()
}

func (store *HashStore) scheduleFlushLocked() {
	if store.flushTimer != nil {
		store.flushTimer.Stop()
	}
	store.flushTimer = time.AfterFunc(store.flushDelay, func() {
		_ = store.Flush()
	})
}

func cloneHashCache(cache hashCache) hashCache {
	cloned := hashCache{Version: cache.Version, Files: make(map[string]cachedFileRecord, len(cache.Files))}
	for path, record := range cache.Files {
		cloned.Files[path] = record
	}
	return cloned
}

func (store *HashStore) useKnownHashes(source func(string) (string, bool)) {
	store.mu.Lock()
	store.knownHash = source
	store.mu.Unlock()
}

func (store *HashStore) ModelHash(configContent []byte) string {
	return ModelReferenceHash(configContent, store.HashFile)
}

func (store *HashStore) HashFile(path string) (string, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", false
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	info, err := os.Stat(absolute)
	if err != nil || info.IsDir() {
		return "", false
	}

	store.mu.Lock()
	store.seen[absolute] = struct{}{}
	cached, ok := store.cache.Files[absolute]
	if ok && cached.Size == info.Size() && cached.ModTimeNano == info.ModTime().UnixNano() {
		hash := cached.Hash
		store.mu.Unlock()
		return hash, true
	}
	knownHash := store.knownHash
	store.mu.Unlock()

	hash, known := "", false
	if knownHash != nil {
		hash, known = knownHash(absolute)
	}
	if !known {
		var err error
		if hash, err = hashFileContent(absolute); err != nil {
			return "", false
		}
	}

	store.mu.Lock()
	store.cache.Files[absolute] = cachedFileRecord{
		Size:        info.Size(),
		ModTimeNano: info.ModTime().UnixNano(),
		Hash:        hash,
	}
	store.markDirtyLocked()
	store.mu.Unlock()
	return hash, true
}

func ConfigHash(content []byte) string {
	var value any
	if err := json.Unmarshal(content, &value); err != nil {
		return hashBytes(content)
	}
	normalized := normalizeConfigValue("", withoutDecisionDefault(value))
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return hashBytes(content)
	}
	return hashBytes(encoded)
}

func ModelReferenceHash(content []byte, hashFile func(string) (string, bool)) string {
	var raw map[string]any
	if err := json.Unmarshal(content, &raw); err != nil {
		return ""
	}
	entries := make([]string, 0)
	for key, value := range raw {
		if base, recorded := strings.CutSuffix(key, "_hash"); recorded {
			entries = append(entries, recordedModelHashEntries(base, value)...)
			continue
		}
		if _, ok := pathValueKeys[strings.ToLower(key)]; ok {
			entries = append(entries, modelPathHashEntries(key, value, hashFile)...)
		}
	}
	if len(entries) == 0 {
		return ""
	}
	sort.Strings(entries)
	return hashBytes([]byte(strings.Join(entries, "\n")))
}

func recordedModelHashEntries(base string, value any) []string {
	if !modelassets.IsModelField(base) {
		return nil
	}
	var entries []string
	for _, hash := range stringValues(value) {
		if modelassets.ValidHash(hash) {
			entries = append(entries, strings.ToLower(base)+"="+hash)
		}
	}
	return entries
}

func modelPathHashEntries(key string, value any, hashFile func(string) (string, bool)) []string {
	var entries []string
	for _, path := range stringValues(value) {
		if strings.TrimSpace(path) == "" {
			continue
		}
		entries = append(entries, strings.ToLower(key)+"="+modelPathHash(path, hashFile))
	}
	return entries
}

func modelPathHash(path string, hashFile func(string) (string, bool)) string {
	if hashFile != nil {
		if fileHash, ok := hashFile(path); ok && fileHash != "" {
			return fileHash
		}
	}
	return "missing:" + filenameStem(path)
}

func normalizeConfigValue(key string, value any) any {
	lowerKey := strings.ToLower(key)
	if _, ok := pathValueKeys[lowerKey]; ok {
		return normalizePathValue(value)
	}

	switch typed := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for childKey := range typed {
			keys = append(keys, childKey)
		}
		sort.Strings(keys)
		normalized := map[string]any{}
		for _, childKey := range keys {
			normalized[childKey] = normalizeConfigValue(childKey, typed[childKey])
		}
		return normalized
	case []any:
		normalized := make([]any, 0, len(typed))
		for _, item := range typed {
			normalized = append(normalized, normalizeConfigValue("", item))
		}
		return normalized
	case string:
		if looksLikePath(typed) {
			return "<path>"
		}
		return typed
	default:
		return value
	}
}

func normalizePathValue(value any) any {
	switch typed := value.(type) {
	case []any:
		normalized := make([]any, 0, len(typed))
		for _, item := range typed {
			normalized = append(normalized, normalizePathValue(item))
		}
		return normalized
	case string:
		if strings.TrimSpace(typed) == "" {
			return ""
		}
		return "<path>"
	default:
		return value
	}
}

func looksLikePath(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	if strings.Contains(trimmed, `:\`) || strings.Contains(trimmed, ":/") {
		return true
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) {
		return true
	}
	return strings.Contains(trimmed, "/") || strings.Contains(trimmed, `\`)
}

func hashFileContent(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func hashBytes(content []byte) string {
	hash := sha256.Sum256(content)
	return hex.EncodeToString(hash[:])
}
