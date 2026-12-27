package backendrelease

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

type Release struct {
	ID          string
	Tag         string
	PublishedAt time.Time
	Prerelease  bool
	Rolling     bool
	Assets      []Asset
}

type Asset struct {
	Name      string
	URL       string
	SHA256    string
	Size      int64
	UpdatedAt time.Time
}

type ResolvedRelease struct {
	ID       string
	Tag      string
	Payloads []Asset
}

type ReleaseRequest struct {
	BackendID          string
	AssetGlob          string
	Node               Node
	IncludePrereleases bool
}

func ResolveRelease(releases []Release, request ReleaseRequest) (ResolvedRelease, error) {
	var newestRefusal error
	for _, release := range newestFirst(releases) {
		if release.Prerelease && !request.IncludePrereleases || len(release.Assets) == 0 {
			continue
		}
		payloads, err := selectReleasePayloads(request, release.Assets)
		if err == nil {
			return ResolvedRelease{ID: release.ID, Tag: release.Tag, Payloads: payloads}, nil
		}
		refusal := fmt.Errorf("%s release %s: %w; set an exact asset glob or binary URL to override", request.BackendID, release.Tag, err)
		if !errors.Is(err, errNoUsableBuild) {
			return ResolvedRelease{}, refusal
		}
		if newestRefusal == nil {
			newestRefusal = refusal
		}
	}
	if newestRefusal != nil {
		return ResolvedRelease{}, newestRefusal
	}
	return ResolvedRelease{}, fmt.Errorf("%s has no eligible release", request.BackendID)
}

func newestFirst(releases []Release) []Release {
	ordered := append([]Release(nil), releases...)
	sort.SliceStable(ordered, func(left int, right int) bool {
		return ordered[left].PublishedAt.After(ordered[right].PublishedAt)
	})
	return ordered
}
