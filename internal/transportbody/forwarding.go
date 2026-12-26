package transportbody

import "context"

func (body *ArrivingBody) ForwardingContext(received context.Context) (context.Context, context.CancelCauseFunc) {
	forwarding, cancel := context.WithCancelCause(context.WithoutCancel(received))
	stopFollowing := context.AfterFunc(received, func() {
		if body.arrivedCompletely() {
			cancel(context.Cause(received))
		}
	})
	return forwarding, func(cause error) {
		stopFollowing()
		cancel(cause)
	}
}

func (body *ArrivingBody) arrivedCompletely() bool {
	body.mu.Lock()
	defer body.mu.Unlock()
	return body.state == bodyComplete
}
