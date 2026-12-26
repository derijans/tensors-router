package backendrelease

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const supportedManifestSchema = 1

type SignedManifest struct {
	Schema            int                     `json:"schema"`
	Repository        string                  `json:"repository"`
	PrereleaseChannel bool                    `json:"prerelease_channel,omitempty"`
	Releases          []SignedManifestRelease `json:"releases"`
}

type SignedManifestRelease struct {
	ID          string                  `json:"id"`
	Tag         string                  `json:"tag"`
	PublishedAt time.Time               `json:"published_at"`
	Prerelease  bool                    `json:"prerelease,omitempty"`
	Payloads    []SignedManifestPayload `json:"payloads"`
}

type SignedManifestPayload struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Length int64  `json:"length"`
	SHA256 string `json:"sha256"`
}

func ParseSignedManifest(content []byte, backendID string, repositoryURL string) (SignedManifest, error) {
	var manifest SignedManifest
	if err := json.Unmarshal(content, &manifest); err != nil {
		return SignedManifest{}, fmt.Errorf("decode trusted %s manifest: %w", backendID, err)
	}
	if manifest.Schema != supportedManifestSchema {
		return SignedManifest{}, fmt.Errorf("trusted %s manifest has unsupported schema %d", backendID, manifest.Schema)
	}
	if normalizeRepositoryURL(manifest.Repository) != normalizeRepositoryURL(repositoryURL) {
		return SignedManifest{}, fmt.Errorf("trusted %s manifest does not authorize repository %s", backendID, repositoryURL)
	}
	return manifest, nil
}

func (manifest SignedManifest) Resolve(request ReleaseRequest) (ResolvedRelease, error) {
	request.IncludePrereleases = request.IncludePrereleases || manifest.PrereleaseChannel
	releases, err := manifest.releases(request.IncludePrereleases)
	if err != nil {
		return ResolvedRelease{}, fmt.Errorf("trusted %s manifest: %w", request.BackendID, err)
	}
	resolved, err := ResolveRelease(releases, request)
	if err != nil {
		return ResolvedRelease{}, fmt.Errorf("trusted manifest: %w", err)
	}
	return resolved, nil
}

func (manifest SignedManifest) releases(includePrereleases bool) ([]Release, error) {
	releases := make([]Release, 0, len(manifest.Releases))
	for _, signed := range manifest.Releases {
		if signed.Prerelease && !includePrereleases {
			continue
		}
		release, err := signed.release()
		if err != nil {
			return nil, err
		}
		releases = append(releases, release)
	}
	return releases, nil
}

func (signed SignedManifestRelease) release() (Release, error) {
	assets := make([]Asset, len(signed.Payloads))
	for index, payload := range signed.Payloads {
		if payload.Length <= 0 || !ValidSHA256(payload.SHA256) {
			return Release{}, fmt.Errorf("invalid payload metadata for %s", payload.Name)
		}
		if err := ValidateHTTPSURL(payload.URL); err != nil {
			return Release{}, fmt.Errorf("payload URL for %s %w", payload.Name, err)
		}
		assets[index] = Asset{Name: payload.Name, URL: payload.URL, SHA256: payload.SHA256, Size: payload.Length}
	}
	return Release{ID: signed.ID, Tag: signed.Tag, PublishedAt: signed.PublishedAt, Prerelease: signed.Prerelease, Assets: assets}, nil
}

func normalizeRepositoryURL(value string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "/"))
}

func ValidSHA256(value string) bool {
	digest, err := hex.DecodeString(value)
	return err == nil && len(digest) == 32 && value == strings.ToLower(value)
}
