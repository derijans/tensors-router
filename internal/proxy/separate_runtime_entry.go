package proxy

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"

	"tensors-router/internal/unloadpolicy"
)

const separateEntryIdentityHashLength = 8

type separatePoolKey struct {
	filename string
	lane     SeparatePoolLane
}

type separateRuntimeEntry struct {
	localID   string
	filename  string
	mode      string
	lane      SeparatePoolLane
	readiness backendReadiness
	runtime   *backendRuntime
	triggers  unloadpolicy.Selection
	lastUse   uint64
	pins      int
}

func (entry *separateRuntimeEntry) key() separatePoolKey {
	return separatePoolKey{filename: entry.filename, lane: entry.lane}
}

func (entry *separateRuntimeEntry) name() string {
	if entry.runtime == nil {
		return entry.filename
	}
	return entry.runtime.name
}

func (entry *separateRuntimeEntry) unloadLaneLabel() string {
	return separateLaneLabel(entry.readiness)
}

func separateLaneLabel(readiness backendReadiness) string {
	switch readiness {
	case readinessEmbeddings:
		return "embeddings"
	case readinessImage:
		return "image"
	case readinessSpeech, readinessTranscription:
		return "voice"
	case readinessMusic:
		return "music"
	default:
		return "text"
	}
}

func separateRuntimeEntryName(mode string, lane SeparatePoolLane, modelID string, filename string) string {
	identity := modelID
	if strings.TrimSpace(identity) == "" {
		identity = filename
	}
	digest := sha256.Sum256([]byte(identity))
	identityHash := hex.EncodeToString(digest[:])[:separateEntryIdentityHashLength]
	return mode + "-separate-" + string(lane) + "-" + separateRuntimeSlug(modelID, filename) + "-" + identityHash
}

func separateRuntimeSlug(modelID string, filename string) string {
	slug := strings.TrimSpace(modelID)
	if slug == "" {
		base := filepath.Base(strings.TrimSpace(filename))
		slug = strings.TrimSuffix(base, filepath.Ext(base))
	}
	slug = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		default:
			return '-'
		}
	}, slug)
	if slug == "" {
		return "config"
	}
	return slug
}
