package catalog

import (
	"encoding/json"
	"slices"
	"strings"
)

const (
	RunSeparateKey            = "router_run_separate"
	LegacyRunEmbedSeparateKey = "run_embed_separate"
)

var runSeparateKeys = []string{RunSeparateKey, LegacyRunEmbedSeparateKey}

func (metadata RuntimeConfig) RunsSeparate() bool {
	return metadata.RouterRunSeparate || metadata.RunEmbedSeparate
}

func (metadata RuntimeConfig) UsesLegacyRunEmbedSeparate() bool {
	return metadata.RunEmbedSeparate
}

func isRunSeparateKey(key string) bool {
	return slices.ContainsFunc(runSeparateKeys, func(runSeparateKey string) bool {
		return strings.EqualFold(key, runSeparateKey)
	})
}

func configValuesRunSeparate(values map[string]json.RawMessage) bool {
	for key, value := range values {
		var enabled bool
		if isRunSeparateKey(key) && json.Unmarshal(value, &enabled) == nil && enabled {
			return true
		}
	}
	return false
}
