package kobold

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestStartCancelledDuringTheHealthProbeKeepsTheRunningProcess(t *testing.T) {
	probed := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		probed <- struct{}{}
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	cmd := startSleepingProcess(t)
	manager := managerOnProcessWithPort(t, server.URL, cmd)
	manager.probeClient.Timeout = time.Minute
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	started := make(chan error, 1)
	go func() { started <- manager.Start(ctx) }()
	<-probed
	cancel()

	if err := <-started; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled start returned %v", err)
	}
	if manager.cmd != cmd {
		t.Fatal("a cancelled request stopped the running KoboldCpp")
	}
}
