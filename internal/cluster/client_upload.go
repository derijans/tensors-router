package cluster

import (
	"context"
	"errors"
	"io"
	"net/http"
)

var errUploadWithoutSize = errors.New("a streamed cluster request needs its size")

type StreamedBody struct {
	Content   io.Reader
	SizeBytes int64
}

func (client *Client) SendStream(ctx context.Context, method string, baseURL string, path string, body StreamedBody) (RawResponse, error) {
	if body.SizeBytes <= 0 {
		return RawResponse{}, errUploadWithoutSize
	}
	target, err := client.joinedAllowedURL(baseURL, path)
	if err != nil {
		return RawResponse{}, err
	}
	request, err := http.NewRequestWithContext(ctx, method, target, body.Content)
	if err != nil {
		return RawResponse{}, err
	}
	request.ContentLength = body.SizeBytes
	request.Header.Set("Content-Type", "application/octet-stream")
	request.Header.Set("Expect", "100-continue")
	client.setAuthorization(request)
	streaming := client.withoutTimeLimit()
	streaming.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return send(streaming, request)
}
