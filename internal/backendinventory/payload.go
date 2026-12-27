package backendinventory

import (
	"strings"
	"time"
)

type Payload struct {
	Name       string    `json:"name"`
	SHA256     string    `json:"sha256"`
	SizeBytes  int64     `json:"size_bytes"`
	ETag       string    `json:"etag,omitempty"`
	ModifiedAt time.Time `json:"modified_at,omitzero"`
}

type Comparison string

const (
	SameContent    Comparison = "same"
	OtherContent   Comparison = "other"
	UnknownContent Comparison = "unknown"
)

func (payload Payload) CompareWith(remote Payload) Comparison {
	bothNamed := func(one string, other string) bool { return one != "" && other != "" }
	switch {
	case bothNamed(payload.SHA256, remote.SHA256):
		return comparisonOf(strings.EqualFold(payload.SHA256, remote.SHA256))
	case payload.SizeBytes > 0 && remote.SizeBytes > 0 && payload.SizeBytes != remote.SizeBytes:
		return OtherContent
	case bothNamed(payload.ETag, remote.ETag) && strongETag(payload.ETag) == strongETag(remote.ETag):
		return SameContent
	case !payload.ModifiedAt.IsZero() && !remote.ModifiedAt.IsZero():
		return comparisonOf(payload.ModifiedAt.Equal(remote.ModifiedAt))
	case bothNamed(payload.ETag, remote.ETag):
		return OtherContent
	default:
		return UnknownContent
	}
}

func comparisonOf(same bool) Comparison {
	if same {
		return SameContent
	}
	return OtherContent
}

func strongETag(etag string) string {
	return strings.TrimPrefix(etag, "W/")
}
