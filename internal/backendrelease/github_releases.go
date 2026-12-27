package backendrelease

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	gitHubAPIBase               = "https://api.github.com"
	gitHubAPIVersion            = "2022-11-28"
	releasesPerPage             = 30
	maximumReleaseResponseBytes = 16 << 20
	releaseRequestTimeout       = 2 * time.Minute
	finishedAssetState          = "uploaded"
)

var (
	ErrReleaseGone = errors.New("this release is no longer published; check again and choose another one")

	gitHubReleaseID = regexp.MustCompile(`^[0-9]{1,20}$`)
)

type GitHubReleases struct {
	client  *http.Client
	apiBase string
	gate    *requestGate
}

type ReleaseListing struct {
	Releases    []Release
	ETag        string
	NotModified bool
}

type gitHubRelease struct {
	ID          int64         `json:"id"`
	TagName     string        `json:"tag_name"`
	PublishedAt time.Time     `json:"published_at"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	Assets      []gitHubAsset `json:"assets"`
}

type gitHubAsset struct {
	Name               string    `json:"name"`
	BrowserDownloadURL string    `json:"browser_download_url"`
	Digest             string    `json:"digest"`
	Size               int64     `json:"size"`
	State              string    `json:"state"`
	UpdatedAt          time.Time `json:"updated_at"`
}

func NewGitHubReleases(client *http.Client) *GitHubReleases {
	return &GitHubReleases{client: client, apiBase: gitHubAPIBase, gate: newRequestGate()}
}

func (source *GitHubReleases) List(ctx context.Context, repositoryURL string, knownETag string) (ReleaseListing, error) {
	repository, err := ParseGitHubRepository(repositoryURL)
	if err != nil {
		return ReleaseListing{}, fmt.Errorf("the repository address %w", err)
	}
	query := url.Values{"per_page": {strconv.Itoa(releasesPerPage)}}
	var published []gitHubRelease
	response, err := source.get(ctx, repository, "?"+query.Encode(), knownETag, &published)
	if err != nil {
		return ReleaseListing{}, err
	}
	if response.StatusCode == http.StatusNotModified {
		return ReleaseListing{ETag: knownETag, NotModified: true}, nil
	}
	if response.StatusCode != http.StatusOK {
		return ReleaseListing{}, fmt.Errorf("GitHub answered the request for the releases of %s/%s with status %d", repository.Owner, repository.Name, response.StatusCode)
	}
	return ReleaseListing{Releases: publicReleases(published), ETag: response.Header.Get("ETag")}, nil
}

func (source *GitHubReleases) Tagged(ctx context.Context, repositoryURL string, tag string, knownETag string) (ReleaseListing, error) {
	repository, err := ParseGitHubRepository(repositoryURL)
	if err != nil {
		return ReleaseListing{}, fmt.Errorf("the repository address %w", err)
	}
	var published gitHubRelease
	response, err := source.get(ctx, repository, "/tags/"+url.PathEscape(tag), knownETag, &published)
	if err != nil {
		return ReleaseListing{}, err
	}
	switch response.StatusCode {
	case http.StatusNotModified:
		return ReleaseListing{ETag: knownETag, NotModified: true}, nil
	case http.StatusNotFound:
		return ReleaseListing{}, nil
	case http.StatusOK:
		return ReleaseListing{Releases: publicReleases([]gitHubRelease{published}), ETag: response.Header.Get("ETag")}, nil
	default:
		return ReleaseListing{}, fmt.Errorf("GitHub answered the request for release %s of %s/%s with status %d", tag, repository.Owner, repository.Name, response.StatusCode)
	}
}

func (source *GitHubReleases) Release(ctx context.Context, repositoryURL string, releaseID string) (Release, error) {
	repository, err := ParseGitHubRepository(repositoryURL)
	if err != nil {
		return Release{}, fmt.Errorf("the repository address %w", err)
	}
	if !gitHubReleaseID.MatchString(releaseID) {
		return Release{}, ErrReleaseGone
	}
	var published gitHubRelease
	response, err := source.get(ctx, repository, "/"+releaseID, "", &published)
	if err != nil {
		return Release{}, err
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusNotFound {
		return Release{}, fmt.Errorf("GitHub answered the request for release %s of %s/%s with status %d", releaseID, repository.Owner, repository.Name, response.StatusCode)
	}
	releases := publicReleases([]gitHubRelease{published})
	if response.StatusCode == http.StatusNotFound || len(releases) == 0 || releases[0].ID != releaseID {
		return Release{}, ErrReleaseGone
	}
	return releases[0], nil
}

func (source *GitHubReleases) get(ctx context.Context, repository GitHubRepository, suffix string, knownETag string, result any) (*http.Response, error) {
	leave, err := source.gate.enter(ctx)
	if err != nil {
		return nil, err
	}
	defer leave()
	ctx, cancel := context.WithTimeout(ctx, releaseRequestTimeout)
	defer cancel()
	address := source.apiBase + path.Join("/repos", repository.Owner, repository.Name, "releases") + suffix
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", gitHubAPIVersion)
	if knownETag != "" {
		request.Header.Set("If-None-Match", knownETag)
	}
	response, err := source.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("ask GitHub for releases: %w", WithoutAddress(err))
	}
	defer response.Body.Close()
	if err := source.gate.observe(response); err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		return response, nil
	}
	return response, decodeLimited(response.Body, result)
}

func decodeLimited(body io.Reader, result any) error {
	content, err := io.ReadAll(io.LimitReader(body, maximumReleaseResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read the releases from GitHub: %w", err)
	}
	if len(content) > maximumReleaseResponseBytes {
		return fmt.Errorf("the release list from GitHub is larger than %d MiB", maximumReleaseResponseBytes>>20)
	}
	if err := json.Unmarshal(content, result); err != nil {
		return fmt.Errorf("read the releases from GitHub: %w", err)
	}
	return nil
}

func publicReleases(published []gitHubRelease) []Release {
	releases := make([]Release, 0, len(published))
	for _, release := range published {
		if release.Draft {
			continue
		}
		releases = append(releases, Release{ID: strconv.FormatInt(release.ID, 10), Tag: release.TagName, PublishedAt: release.PublishedAt, Prerelease: release.Prerelease, Assets: finishedAssets(release.Assets)})
	}
	return releases
}

func finishedAssets(published []gitHubAsset) []Asset {
	assets := make([]Asset, 0, len(published))
	for _, asset := range published {
		if asset.State == "" || asset.State == finishedAssetState {
			assets = append(assets, Asset{Name: asset.Name, URL: asset.BrowserDownloadURL, SHA256: sha256FromDigest(asset.Digest), Size: asset.Size, UpdatedAt: asset.UpdatedAt})
		}
	}
	return assets
}

func sha256FromDigest(digest string) string {
	value, isSHA256 := strings.CutPrefix(strings.ToLower(strings.TrimSpace(digest)), "sha256:")
	if !isSHA256 || !ValidSHA256(value) {
		return ""
	}
	return value
}
