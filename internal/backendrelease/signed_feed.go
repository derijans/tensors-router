package backendrelease

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	tufmetadata "github.com/theupdateframework/go-tuf/v2/metadata"
	tufconfig "github.com/theupdateframework/go-tuf/v2/metadata/config"
	"github.com/theupdateframework/go-tuf/v2/metadata/trustedmetadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/updater"
)

var ErrPlatformNotInFeed = errors.New("the signed feed was verified and has no builds for this platform")

type SignedFeed struct {
	MetadataURL string
	TrustedRoot []byte
	Client      *http.Client
	CacheDir    string
}

func (feed SignedFeed) FetchManifest(ctx context.Context, backendID string, node Node) ([]byte, *StagedTrust, error) {
	metadataURL, err := feed.address()
	if err != nil {
		return nil, nil, err
	}
	trust, err := stageTrust(feed.CacheDir)
	if err != nil {
		return nil, nil, err
	}
	client, err := feed.refresh(ctx, metadataURL, trust.StagingDir)
	if err != nil {
		trust.Discard()
		return nil, nil, err
	}
	content, err := downloadManifest(client, trust.StagingDir, manifestTargetPath(backendID, node))
	if err != nil {
		trust.Discard()
		return nil, nil, err
	}
	return content, trust, nil
}

func (feed SignedFeed) ReadManifest(ctx context.Context, backendID string, node Node) ([]byte, error) {
	metadataURL, err := feed.address()
	if err != nil {
		return nil, err
	}
	if err := removeAbandonedStaging(feed.CacheDir); err != nil {
		return nil, err
	}
	trust, err := stageTrust(feed.CacheDir)
	if err != nil {
		return nil, err
	}
	defer trust.Discard()
	client, err := feed.refresh(ctx, metadataURL, trust.StagingDir)
	if err != nil {
		return nil, err
	}
	content, manifestErr := downloadManifest(client, trust.StagingDir, manifestTargetPath(backendID, node))
	if err := trust.Keep(); err != nil {
		return nil, fmt.Errorf("keep the verified signed feed: %w", err)
	}
	return content, manifestErr
}

func (feed SignedFeed) address() (string, error) {
	metadataURL := strings.TrimRight(strings.TrimSpace(feed.MetadataURL), "/")
	if err := ValidateHTTPSURL(metadataURL); err != nil {
		return "", fmt.Errorf("signed feed address %w", err)
	}
	return metadataURL, nil
}

func (feed SignedFeed) refresh(ctx context.Context, metadataURL string, stagingDir string) (*updater.Updater, error) {
	metadataDir := filepath.Join(stagingDir, "metadata")
	root, err := newestKnownRoot(metadataDir, feed.TrustedRoot)
	if err != nil {
		return nil, err
	}
	configuration, err := tufconfig.New(metadataURL, root)
	if err != nil {
		return nil, err
	}
	configuration.LocalMetadataDir = metadataDir
	configuration.LocalTargetsDir = filepath.Join(stagingDir, "targets")
	configuration.RemoteTargetsURL = strings.TrimSuffix(metadataURL, "/metadata") + "/targets"
	configuration.Fetcher = contextFetcher{ctx: ctx, client: feed.Client}
	client, err := updater.New(configuration)
	if err != nil {
		return nil, fmt.Errorf("initialize trusted update metadata: %w", err)
	}
	if err := client.Refresh(); err != nil {
		return nil, fmt.Errorf("refresh trusted update metadata: %w", err)
	}
	return client, nil
}

func downloadManifest(client *updater.Updater, stagingDir string, manifestPath string) ([]byte, error) {
	targetInfo, err := client.GetTargetInfo(manifestPath)
	if err != nil {
		if isAbsentFromVerifiedFeed(client.GetTrustedMetadataSet(), manifestPath) {
			return nil, fmt.Errorf("trusted manifest %s: %w", manifestPath, ErrPlatformNotInFeed)
		}
		return nil, fmt.Errorf("trusted manifest %s: %w", manifestPath, err)
	}
	_, content, err := client.DownloadTarget(targetInfo, filepath.Join(stagingDir, "targets", url.PathEscape(manifestPath)), "")
	if err != nil {
		return nil, fmt.Errorf("download trusted manifest %s: %w", manifestPath, err)
	}
	return content, nil
}

func isAbsentFromVerifiedFeed(verified trustedmetadata.TrustedMetadata, manifestPath string) bool {
	waiting := []string{tufmetadata.TARGETS}
	visited := map[string]bool{}
	for len(waiting) > 0 {
		role := waiting[len(waiting)-1]
		waiting = waiting[:len(waiting)-1]
		if visited[role] {
			continue
		}
		visited[role] = true
		targets := verified.Targets[role]
		if targets == nil || targets.Signed.Targets[manifestPath] != nil {
			return false
		}
		if targets.Signed.Delegations == nil {
			continue
		}
		for _, delegated := range targets.Signed.Delegations.GetRolesForTarget(manifestPath) {
			waiting = append(waiting, delegated.Name)
			if delegated.Terminating {
				break
			}
		}
	}
	return true
}

func manifestTargetPath(backendID string, node Node) string {
	return path.Join("upstreams", backendID, node.OS+"-"+node.Architecture+".json")
}

type contextFetcher struct {
	ctx    context.Context
	client *http.Client
}

func (fetcher contextFetcher) DownloadFile(rawURL string, maxLength int64, timeout time.Duration) ([]byte, error) {
	ctx := fetcher.ctx
	cancel := func() {}
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, timeout)
	}
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	response, err := fetcher.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("read the signed feed from %s: %w", request.URL.Hostname(), WithoutAddress(err))
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, &tufmetadata.ErrDownloadHTTP{StatusCode: response.StatusCode, URL: rawURL}
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, maxLength+1))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > maxLength {
		return nil, fmt.Errorf("trusted metadata download from %s exceeds %d bytes", rawURL, maxLength)
	}
	return content, nil
}
