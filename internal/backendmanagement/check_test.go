package backendmanagement

import (
	"errors"
	"testing"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease"
	"tensors-router/internal/backendrelease/feedtest"
	"tensors-router/internal/hardware"
)

func (node *node) check(t *testing.T) UpdateStatus {
	t.Helper()
	status, err := node.manager.CheckForUpdate(t.Context(), backendkind.LlamaServer)
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func (node *node) expectUpdate(t *testing.T, state UpdateState, releaseID string, trust backendinventory.Trust) {
	t.Helper()
	status, err := node.manager.UpdateStatus(t.Context(), backendkind.LlamaServer)
	if err != nil {
		t.Fatal(err)
	}
	if status.State != state || status.Check.Found == nil || status.Check.Found.ReleaseID != releaseID || status.Check.Found.Trust != trust {
		t.Fatalf("status = %s, found %+v, want %s, release %s, %s", status.State, status.Check.Found, state, releaseID, trust)
	}
}

func TestACheckUsesTheFeedAndGitHubOnlyForAMissingGPUBuild(t *testing.T) {
	world := newInternet(t)
	cpu := world.storeLlamaBuild(t, "cpu", "b1")
	world.publishFeed(t, world.publish(officialLlama, 1, "b1", cpu))
	node, clock := newNodeOnline(t, world, hardware.Info{})
	node.check(t)
	node.expectUpdate(t, UpdateNotInstalled, "1", backendinventory.TrustSigned)
	if world.gitHubRequests != 0 {
		t.Fatalf("GitHub was asked %d times for a build that the feed has", world.gitHubRequests)
	}

	world.publish(officialLlama, 2, "b2", world.storeLlamaBuild(t, "cuda-12.4", "b2"), world.storeCUDARuntime(t, "b2"))
	node.manager.releases.hardware = hardware.NewStatic(nvidiaNode())
	clock.advance(time.Hour)
	status := node.check(t)
	node.expectUpdate(t, UpdateNotInstalled, "2", backendinventory.TrustGitHubChecksum)
	if files := status.Check.Found.Files; world.gitHubRequests != 1 || len(files) != 2 {
		t.Fatalf("%d requests, files %+v", world.gitHubRequests, files)
	}
}

func TestAnOlderFeedIsRefusedAfterACheckWithoutAnInstall(t *testing.T) {
	world := newInternet(t)
	release := world.publish(officialLlama, 1, "b1", world.storeLlamaBuild(t, "cpu", "b1"))
	world.feedVersion = 6
	world.publishFeed(t, release)
	node, clock := newNodeOnline(t, world, hardware.Info{})
	node.check(t)

	world.feedVersion = 2
	world.publishFeed(t, release)
	clock.advance(time.Hour)
	status, err := node.manager.CheckForUpdate(t.Context(), backendkind.LlamaServer)
	if err == nil || status.State != UpdateCheckFailed || status.Check.Error == "" {
		t.Fatalf("status = %+v (%v), want a failed check", status, err)
	}
	if status.Check.Found == nil || !status.Check.SucceededAt.Before(status.Check.CheckedAt) {
		t.Fatalf("the last good result was lost: %+v", status.Check)
	}
	if world.gitHubRequests != 0 {
		t.Fatalf("GitHub was asked %d times", world.gitHubRequests)
	}
}

func TestAllBackendsShareOneFeedCache(t *testing.T) {
	world := newInternet(t)
	world.feedVersion = 6
	world.publishFeed(t)
	world.publish(officialLlama, 1, "b1", world.storeLlamaBuild(t, "cpu", "b1"))
	node, _ := newNodeOnline(t, world, hardware.Info{})
	node.check(t)
	world.feedVersion = 2
	world.publishFeed(t)
	if _, err := node.manager.CheckForUpdate(t.Context(), backendkind.WhisperServer); err == nil {
		t.Fatal("whisper.cpp accepted a feed that is older than the one llama.cpp has seen")
	}
}

func TestTheRateLimitIsShownAndRespected(t *testing.T) {
	world := newInternet(t)
	node, clock := newNodeOnline(t, world, hardware.Info{})
	reset := time.Now().Add(40 * time.Minute).Truncate(time.Second)
	world.refuseGitHubUntil(reset)
	var limited *backendrelease.RateLimitError
	expectLimit := func(requests int) {
		t.Helper()
		_, err := node.manager.CheckForUpdate(t.Context(), backendkind.LlamaServer)
		if !errors.As(err, &limited) || limited.Until.Sub(reset).Abs() > 2*time.Second || world.gitHubRequests != requests {
			t.Fatalf("got %v after %d requests, want a pause until %s after %d", err, world.gitHubRequests, reset, requests)
		}
	}
	expectLimit(1)
	clock.advance(30 * time.Minute)
	expectLimit(1)
	status, err := node.manager.UpdateStatus(t.Context(), backendkind.LlamaServer)
	if err != nil || status.State != UpdateCheckFailed || !status.Check.RetryAt.Equal(limited.Until.Truncate(time.Millisecond)) {
		t.Fatalf("status = %+v (%v), want it to show %s", status, err, limited.Until)
	}
	if _, err := node.manager.Releases(t.Context(), backendkind.LlamaServer); !errors.As(err, &limited) || world.gitHubRequests != 1 {
		t.Fatalf("listing releases = %v after %d requests", err, world.gitHubRequests)
	}
}

func TestTheButtonIsRefusedForAMinute(t *testing.T) {
	world := newInternet(t)
	world.publish(officialLlama, 1, "b1", world.storeLlamaBuild(t, "cpu", "b1"))
	node, clock := newNodeOnline(t, world, hardware.Info{})
	node.check(t)
	clock.advance(59 * time.Second)
	var tooSoon *CheckTooSoonError
	if _, err := node.manager.CheckForUpdate(t.Context(), backendkind.LlamaServer); !errors.As(err, &tooSoon) {
		t.Fatalf("got %v", err)
	}
	clock.advance(time.Second)
	node.check(t)
	node.expectUpdate(t, UpdateNotInstalled, "1", backendinventory.TrustGitHubChecksum)
	if world.gitHubRequests != 2 {
		t.Fatalf("GitHub got %d requests", world.gitHubRequests)
	}
}

func TestUpdateStates(t *testing.T) {
	early, late := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	found := func(id string, publishedAt time.Time) *backendinventory.FoundRelease {
		return &backendinventory.FoundRelease{ReleaseID: id, PublishedAt: publishedAt, Files: []backendinventory.Payload{{Name: "llama.zip"}}}
	}
	active := func(id string, publishedAt time.Time) *backendinventory.Provenance {
		return &backendinventory.Provenance{ReleaseID: id, ReleasePublishedAt: publishedAt}
	}
	choice := &backendinventory.FoundRelease{ReleaseID: "2", PublishedAt: late, NeedsChoice: true}
	tests := []struct {
		name   string
		check  backendinventory.UpdateCheck
		active *backendinventory.Provenance
		want   UpdateState
	}{
		{"never checked", backendinventory.UpdateCheck{}, active("1", early), UpdateNotChecked},
		{"failed after a success", backendinventory.UpdateCheck{CheckedAt: late, Error: "offline", Found: found("1", early)}, active("1", early), UpdateCheckFailed},
		{"no build", backendinventory.UpdateCheck{CheckedAt: late, Found: &backendinventory.FoundRelease{Reason: "no official build"}}, active("1", early), UpdateNoBuild},
		{"same release", backendinventory.UpdateCheck{CheckedAt: late, Found: found("1", late)}, active("1", early), UpdateUpToDate},
		{"other release with a later date", backendinventory.UpdateCheck{CheckedAt: late, Found: found("2", late)}, active("1", early), UpdateAvailable},
		{"other release with an earlier date", backendinventory.UpdateCheck{CheckedAt: late, Found: found("1", early)}, active("2", late), UpdateUpToDate},
		{"uploaded backend", backendinventory.UpdateCheck{CheckedAt: late, Found: found("2", late)}, active("", time.Time{}), UpdateUnknownVersion},
		{"known release without a date", backendinventory.UpdateCheck{CheckedAt: late, Found: found("2", late)}, active("1", time.Time{}), UpdateUnknownVersion},
		{"nothing installed", backendinventory.UpdateCheck{CheckedAt: late, Found: found("2", late)}, nil, UpdateNotInstalled},
		{"newer release needs a choice", backendinventory.UpdateCheck{CheckedAt: late, Found: choice}, active("1", early), UpdateNeedsChoice},
	}
	for _, test := range tests {
		installation := backendinventory.Installation{}
		if test.active != nil {
			installation.Provenance = *test.active
		}
		if got := updateState(test.check, installation, test.active != nil); got != test.want {
			t.Errorf("%s = %s, want %s", test.name, got, test.want)
		}
	}
}

func TestClosingEndsAWaitingCheck(t *testing.T) {
	world := newInternet(t)
	node, _ := newNodeOnline(t, world, hardware.Info{})
	_, leave, err := node.manager.releases.enter(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer leave()
	result := make(chan error, 1)
	go func() {
		_, err := node.manager.CheckForUpdate(t.Context(), backendkind.LlamaServer)
		result <- err
	}()
	if err := node.manager.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, ErrClosing) {
		t.Fatalf("the check ended with %v", err)
	}
}

func TestAnExpiredFeedIsAnErrorInTheTab(t *testing.T) {
	world := newInternet(t)
	node, _ := newNodeOnline(t, world, hardware.Info{})
	world.feed.Publish(t, feedtest.Publication{Version: 9, Expired: true})
	if _, err := node.manager.CheckForUpdate(t.Context(), backendkind.LlamaServer); err == nil {
		t.Fatal("an expired feed was accepted")
	}
	status, err := node.manager.UpdateStatus(t.Context(), backendkind.LlamaServer)
	if err != nil || status.State != UpdateCheckFailed || world.gitHubRequests != 0 {
		t.Fatalf("status = %+v (%v), GitHub requests = %d", status, err, world.gitHubRequests)
	}
}
