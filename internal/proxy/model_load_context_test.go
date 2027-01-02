package proxy

import (
	"context"
	"errors"
	"testing"
	"time"
)

type slowStartingBackend struct {
	Backend
	limitsItself bool
	start        time.Duration
}

func (backend slowStartingBackend) LimitsItsOwnLoadTime() bool { return backend.limitsItself }

func (backend slowStartingBackend) load(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(backend.start):
		return nil
	}
}

func TestRequestDeadlineEndsOnlyLoadsWithoutTheirOwnLimit(t *testing.T) {
	for _, test := range []struct {
		limitsItself bool
		want         error
	}{
		{limitsItself: true, want: nil},
		{limitsItself: false, want: context.DeadlineExceeded},
	} {
		request, cancelRequest := context.WithTimeout(context.Background(), 20*time.Millisecond)
		backend := slowStartingBackend{limitsItself: test.limitsItself, start: 200 * time.Millisecond}
		loading, finish := contextForModelLoad(request, backend)
		if err := backend.load(loading); !errors.Is(err, test.want) {
			t.Errorf("own limit %v: error = %v, want %v", test.limitsItself, err, test.want)
		}
		finish()
		cancelRequest()
	}
}

func TestCancelledRequestStillEndsALoadWithItsOwnLimit(t *testing.T) {
	request, cancelRequest := context.WithTimeout(context.Background(), time.Minute)
	backend := slowStartingBackend{limitsItself: true, start: 5 * time.Second}
	loading, finish := contextForModelLoad(request, backend)
	defer finish()
	time.AfterFunc(20*time.Millisecond, cancelRequest)

	if err := backend.load(loading); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want the cancellation", err)
	}
}

func TestRemoteVLLMLoadOutlivesTheRequestDeadlineButNotForever(t *testing.T) {
	request, cancelRequest := context.WithTimeout(context.Background(), time.Minute)
	defer cancelRequest()
	requestEnd, _ := request.Deadline()

	for mode, outlivesRequest := range map[string]bool{BackendModeVLLM: true, BackendModeKobold: false} {
		loading, finish := contextForRemoteModelLoad(request, mode)
		end, limited := loading.Deadline()
		if !limited || end.After(requestEnd) != outlivesRequest {
			t.Errorf("%s: limited %v, ends %s after the request", mode, limited, end.Sub(requestEnd))
		}
		finish()
	}
}
