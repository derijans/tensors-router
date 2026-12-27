package backendmanagement

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendrelease"
)

const (
	longestDownloadPause = 60 * time.Second
	longestETag          = 200
)

var errDownloadStalled = errors.New("the download stopped because no data arrived for too long")

type downloads struct {
	client       *http.Client
	longestPause time.Duration
}

func (downloads downloads) payload(file backendrelease.Asset) Payload {
	return Payload{FileName: file.Name, SizeBytes: file.Size, SHA256: file.SHA256, Open: func(ctx context.Context) (io.ReadCloser, error) {
		content, err := downloads.open(ctx, file)
		if err != nil {
			return nil, err
		}
		return content, nil
	}}
}

func (downloads downloads) describe(ctx context.Context, file backendrelease.Asset) (backendinventory.Payload, error) {
	content, err := downloads.open(ctx, file)
	if err != nil {
		return backendinventory.Payload{}, err
	}
	defer content.Close()
	etag, modifiedAt := content.FileVersion()
	return backendinventory.Payload{Name: file.Name, SizeBytes: content.AnnouncedBytes(), ETag: etag, ModifiedAt: modifiedAt}, nil
}

func (downloads downloads) open(ctx context.Context, file backendrelease.Asset) (*download, error) {
	if err := backendrelease.ValidateHTTPSURL(file.URL); err != nil {
		return nil, fmt.Errorf("the download address of %s %w", file.Name, err)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, file.URL, nil)
	if err != nil {
		cancel(nil)
		return nil, fmt.Errorf("the download address of %s cannot be used", file.Name)
	}
	request.Header.Set("Accept-Encoding", "identity")
	response, err := downloads.client.Do(request)
	if err != nil {
		cancel(nil)
		return nil, fmt.Errorf("download from %s: %w", request.URL.Hostname(), backendrelease.WithoutAddress(err))
	}
	if err := checkAnnouncement(response, file); err != nil {
		cancel(nil)
		_ = response.Body.Close()
		return nil, fmt.Errorf("download from %s: %w", request.URL.Hostname(), err)
	}
	stop := time.AfterFunc(downloads.longestPause, func() { cancel(errDownloadStalled) })
	return &download{ctx: ctx, cancel: cancel, body: response.Body, stop: stop, longestPause: downloads.longestPause, announced: max(response.ContentLength, 0), header: response.Header}, nil
}

func checkAnnouncement(response *http.Response, file backendrelease.Asset) error {
	switch {
	case response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone:
		return fmt.Errorf("%s is no longer there (status %d)", file.Name, response.StatusCode)
	case response.StatusCode != http.StatusOK:
		return fmt.Errorf("%s was answered with status %d", file.Name, response.StatusCode)
	case response.ContentLength > MaximumPayloadBytes:
		return fmt.Errorf("%s is larger than the allowed %d GiB", file.Name, int64(MaximumPayloadBytes)>>30)
	case file.Size > 0 && response.ContentLength >= 0 && response.ContentLength != file.Size:
		return fmt.Errorf("%s has %d bytes instead of the published %d", file.Name, response.ContentLength, file.Size)
	default:
		return nil
	}
}

type download struct {
	ctx          context.Context
	cancel       context.CancelCauseFunc
	body         io.ReadCloser
	stop         *time.Timer
	longestPause time.Duration
	announced    int64
	header       http.Header
}

func (download *download) AnnouncedBytes() int64 {
	return download.announced
}

func (download *download) FileVersion() (etag string, modifiedAt time.Time) {
	if etag = download.header.Get("ETag"); len(etag) > longestETag {
		etag = ""
	}
	if parsed, err := http.ParseTime(download.header.Get("Last-Modified")); err == nil {
		modifiedAt = parsed.UTC()
	}
	return etag, modifiedAt
}

func (download *download) Read(buffer []byte) (int, error) {
	count, err := download.body.Read(buffer)
	if count > 0 {
		download.stop.Reset(download.longestPause)
	}
	if err != nil && errors.Is(context.Cause(download.ctx), errDownloadStalled) {
		err = errDownloadStalled
	}
	return count, err
}

func (download *download) Close() error {
	download.stop.Stop()
	download.cancel(nil)
	return download.body.Close()
}
