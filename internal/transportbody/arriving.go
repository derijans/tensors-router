package transportbody

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

const LongestUploadPause = 60 * time.Second

var (
	ErrBodyStalled     = errors.New("the upload stopped because no data arrived for too long")
	ErrBodyInterrupted = errors.New("reading the upload was interrupted")
)

type arrivalState int

const (
	bodyArriving arrivalState = iota
	bodyComplete
	bodyInterrupted
)

type ArrivingBody struct {
	content      io.Reader
	connection   *http.ResponseController
	longestPause time.Duration

	mu    sync.Mutex
	state arrivalState
}

func NewArrivingBody(w http.ResponseWriter, content io.Reader, longestPause time.Duration) *ArrivingBody {
	return &ArrivingBody{content: content, connection: http.NewResponseController(w), longestPause: longestPause}
}

func (body *ArrivingBody) Read(buffer []byte) (int, error) {
	if err := body.allowNextPause(); err != nil {
		return 0, err
	}
	count, err := body.content.Read(buffer)
	switch {
	case errors.Is(err, io.EOF):
		if deadlineErr := body.complete(); deadlineErr != nil {
			return count, deadlineErr
		}
		return count, io.EOF
	case errors.Is(err, os.ErrDeadlineExceeded):
		return count, body.reasonForDeadline()
	default:
		return count, err
	}
}

func (body *ArrivingBody) Close() error {
	body.mu.Lock()
	defer body.mu.Unlock()
	if body.state != bodyArriving {
		return nil
	}
	body.state = bodyInterrupted
	return body.connection.SetReadDeadline(time.Now())
}

func (body *ArrivingBody) allowNextPause() error {
	body.mu.Lock()
	defer body.mu.Unlock()
	switch body.state {
	case bodyInterrupted:
		return ErrBodyInterrupted
	case bodyComplete:
		return nil
	}
	if err := body.connection.SetReadDeadline(time.Now().Add(body.longestPause)); err != nil {
		return fmt.Errorf("limit the pauses of an upload: %w", err)
	}
	return nil
}

func (body *ArrivingBody) complete() error {
	body.mu.Lock()
	defer body.mu.Unlock()
	if body.state != bodyArriving {
		return nil
	}
	body.state = bodyComplete
	return body.connection.SetReadDeadline(time.Time{})
}

func (body *ArrivingBody) reasonForDeadline() error {
	body.mu.Lock()
	defer body.mu.Unlock()
	if body.state == bodyInterrupted {
		return ErrBodyInterrupted
	}
	return ErrBodyStalled
}
