package backendrelease

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendkind"
)

const testRepositoryURL = "https://github.com/owner/repository"

func resolveSignedManifest(content []byte, request ReleaseRequest) (ResolvedRelease, error) {
	manifest, err := ParseSignedManifest(content, request.BackendID, testRepositoryURL)
	if err != nil {
		return ResolvedRelease{}, err
	}
	return manifest.Resolve(request)
}

func koboldRequest(assetGlob string) ReleaseRequest {
	return ReleaseRequest{BackendID: backendkind.KoboldCPP, AssetGlob: assetGlob}
}

func withPrereleases(request ReleaseRequest) ReleaseRequest {
	request.IncludePrereleases = true
	return request
}

func TestReleaseFromSignedManifestSelectsExactAuthorizedPayload(t *testing.T) {
	request := koboldRequest("kobold-*.zip")
	expected := Asset{
		Name:   "kobold-linux.zip",
		URL:    "https://downloads.example.test/kobold-linux.zip",
		Size:   1234,
		SHA256: strings.Repeat("a", 64),
	}
	content := marshalSignedManifest(t, SignedManifest{
		Schema:     1,
		Repository: "https://github.com/owner/repository/",
		Releases: []SignedManifestRelease{{
			ID:          "stable-id",
			Tag:         "stable-tag",
			PublishedAt: time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC),
			Payloads:    []SignedManifestPayload{{Name: expected.Name, URL: expected.URL, Length: expected.Size, SHA256: expected.SHA256}},
		}},
	})

	release, err := resolveSignedManifest(content, request)
	if err != nil {
		t.Fatal(err)
	}
	if release.ID != "stable-id" || release.Tag != "stable-tag" || !reflect.DeepEqual(release.Payloads, []Asset{expected}) {
		t.Fatalf("unexpected authorized release %#v", release)
	}
}

func TestReleaseFromSignedManifestPrereleasePolicy(t *testing.T) {
	request := koboldRequest("kobold-*")
	stable := SignedManifestRelease{
		ID:          "stable",
		Tag:         "stable",
		PublishedAt: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
		Payloads:    []SignedManifestPayload{validSignedPayload("kobold-stable")},
	}
	preview := SignedManifestRelease{
		ID:          "preview",
		Tag:         "preview",
		PublishedAt: time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC),
		Prerelease:  true,
		Payloads:    []SignedManifestPayload{validSignedPayload("kobold-preview")},
	}
	content := marshalSignedManifest(t, SignedManifest{Schema: 1, Repository: testRepositoryURL, Releases: []SignedManifestRelease{stable, preview}})

	withoutPrerelease, err := resolveSignedManifest(content, request)
	if err != nil {
		t.Fatal(err)
	}
	withPrerelease, err := resolveSignedManifest(content, withPrereleases(request))
	if err != nil {
		t.Fatal(err)
	}
	if withoutPrerelease.ID != "stable" || withPrerelease.ID != "preview" {
		t.Fatalf("unexpected prerelease selection stable=%#v preview=%#v", withoutPrerelease, withPrerelease)
	}
}

func TestReleaseFromSignedManifestAcceptsPrereleaseOnlyChannel(t *testing.T) {
	request := koboldRequest("kobold-*")
	nightly := SignedManifestRelease{
		ID:          "nightly",
		Tag:         "b5907",
		PublishedAt: time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC),
		Prerelease:  true,
		Payloads:    []SignedManifestPayload{validSignedPayload("kobold-nightly")},
	}
	prereleaseChannel := SignedManifest{Schema: 1, Repository: testRepositoryURL, PrereleaseChannel: true, Releases: []SignedManifestRelease{nightly}}

	release, err := resolveSignedManifest(marshalSignedManifest(t, prereleaseChannel), request)
	if err != nil {
		t.Fatalf("prerelease-only channel must resolve without updates.include_prereleases: %v", err)
	}
	if release.ID != "nightly" {
		t.Fatalf("resolved %#v, want nightly", release)
	}

	stableChannel := prereleaseChannel
	stableChannel.PrereleaseChannel = false
	_, err = resolveSignedManifest(marshalSignedManifest(t, stableChannel), request)
	if err == nil || !strings.Contains(err.Error(), "has no eligible release") {
		t.Fatalf("stable channel without include_prereleases must skip the prerelease, got %v", err)
	}
}

func TestReleaseFromSignedManifestRejectsUnauthorizedOrIncompletePayloads(t *testing.T) {
	request := koboldRequest("kobold-*")
	tests := []struct {
		name       string
		repository string
		payload    SignedManifestPayload
	}{
		{name: "repository", repository: "https://github.com/other/repository", payload: validSignedPayload("kobold-valid")},
		{name: "length", repository: testRepositoryURL, payload: SignedManifestPayload{Name: "kobold-invalid", URL: "https://downloads.example.test/kobold-invalid", Length: 0, SHA256: strings.Repeat("a", 64)}},
		{name: "digest", repository: testRepositoryURL, payload: SignedManifestPayload{Name: "kobold-invalid", URL: "https://downloads.example.test/kobold-invalid", Length: 1, SHA256: "invalid"}},
		{name: "url", repository: testRepositoryURL, payload: SignedManifestPayload{Name: "kobold-invalid", URL: "http://downloads.example.test/kobold-invalid", Length: 1, SHA256: strings.Repeat("a", 64)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content := marshalSignedManifest(t, SignedManifest{
				Schema:     1,
				Repository: test.repository,
				Releases: []SignedManifestRelease{{
					ID:          "release",
					Tag:         "release",
					PublishedAt: time.Now().UTC(),
					Payloads:    []SignedManifestPayload{test.payload},
				}},
			})
			if _, err := resolveSignedManifest(content, request); err == nil {
				t.Fatal("expected signed manifest rejection")
			}
		})
	}
}

func validSignedPayload(name string) SignedManifestPayload {
	return SignedManifestPayload{Name: name, URL: "https://downloads.example.test/" + name, Length: 1, SHA256: strings.Repeat("a", 64)}
}

func marshalSignedManifest(t *testing.T, manifest SignedManifest) []byte {
	t.Helper()
	content, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	return content
}
