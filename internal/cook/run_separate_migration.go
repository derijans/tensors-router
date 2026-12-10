package cook

import (
	"encoding/json"
	"strings"

	"tensors-router/internal/catalog"
)

func migrateLegacyRunSeparate(body map[string]json.RawMessage) {
	legacyKeys := keysEqualFold(body, catalog.LegacyRunEmbedSeparateKey)
	if len(legacyKeys) == 0 {
		return
	}
	if anyKeyEnabled(body, legacyKeys) {
		for _, key := range keysEqualFold(body, catalog.RunSeparateKey) {
			delete(body, key)
		}
		setJSONBool(body, catalog.RunSeparateKey, true)
	}
	for _, key := range legacyKeys {
		delete(body, key)
	}
}

func keysEqualFold(body map[string]json.RawMessage, wanted string) []string {
	var keys []string
	for key := range body {
		if strings.EqualFold(key, wanted) {
			keys = append(keys, key)
		}
	}
	return keys
}

func anyKeyEnabled(body map[string]json.RawMessage, keys []string) bool {
	for _, key := range keys {
		var enabled bool
		if json.Unmarshal(body[key], &enabled) == nil && enabled {
			return true
		}
	}
	return false
}
