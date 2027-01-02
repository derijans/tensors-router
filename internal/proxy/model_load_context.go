package proxy

import (
	"context"
	"errors"
	"time"
)

const remoteVLLMLoadLimit = 3 * time.Hour

type ownLoadTimeLimiter interface {
	LimitsItsOwnLoadTime() bool
}

func contextForModelLoad(ctx context.Context, backend Backend) (context.Context, context.CancelFunc) {
	if limiter, ok := backend.(ownLoadTimeLimiter); ok && limiter.LimitsItsOwnLoadTime() {
		return contextWithoutDeadline(ctx)
	}
	return context.WithCancel(ctx)
}

func contextForRemoteModelLoad(ctx context.Context, backendMode string) (context.Context, context.CancelFunc) {
	if backendMode != BackendModeVLLM {
		return context.WithCancel(ctx)
	}
	unlimited, stopFollowing := contextWithoutDeadline(ctx)
	limited, cancel := context.WithTimeout(unlimited, remoteVLLMLoadLimit)
	return limited, func() {
		cancel()
		stopFollowing()
	}
}

func contextWithoutDeadline(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(parent))
	stopFollowing := context.AfterFunc(parent, func() {
		if !errors.Is(parent.Err(), context.DeadlineExceeded) {
			cancel()
		}
	})
	return ctx, func() {
		stopFollowing()
		cancel()
	}
}
