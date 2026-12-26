package backendmanagement

import (
	"testing"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/hardware"
)

func TestWhenACheckIsDue(t *testing.T) {
	started := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	official := backendinventory.OfficialSource(backendkind.LlamaServer)
	hourly := official
	hourly.CheckInterval = time.Hour
	lately := started.Add(-time.Hour)
	tests := []struct {
		name     string
		source   backendinventory.Source
		previous backendinventory.UpdateCheck
		want     time.Time
	}{
		{"never checked", official, backendinventory.UpdateCheck{}, started},
		{"checked lately", official, backendinventory.UpdateCheck{CheckedAt: lately}, lately.Add(24 * time.Hour)},
		{"overdue at the start", official, backendinventory.UpdateCheck{CheckedAt: started.Add(-72 * time.Hour)}, started},
		{"failed", official, backendinventory.UpdateCheck{CheckedAt: lately.Add(30 * time.Minute), Error: "offline"}, lately.Add(90 * time.Minute)},
		{"rate limit", official, backendinventory.UpdateCheck{CheckedAt: lately, Error: "limit", RetryAt: started.Add(20 * time.Minute)}, started.Add(20 * time.Minute)},
		{"short interval", hourly, backendinventory.UpdateCheck{CheckedAt: lately.Add(30 * time.Minute)}, lately.Add(90 * time.Minute)},
	}
	for _, test := range tests {
		for share, longest := range map[float64]time.Duration{0: 0, 1: min(test.source.CheckInterval/10, time.Hour)} {
			schedule := newCheckSchedule(started)
			schedule.random = func() float64 { return share }
			due := test.want.Add(longest)
			if schedule.isDue(test.source, test.previous, due.Add(-time.Second)) || !schedule.isDue(test.source, test.previous, due) {
				t.Errorf("%s with random share %v: due at %s, want %s", test.name, share, schedule.dueAt(test.source, test.previous, started), due)
			}
		}
	}
	fork := backendinventory.Source{BackendID: backendkind.LlamaServer, Kind: backendinventory.SourceGitHub}
	if newCheckSchedule(started).isDue(fork, backendinventory.UpdateCheck{}, started.Add(1000*time.Hour)) {
		t.Error("a source that is not official is checked by the timer")
	}
}

func TestTheTimerChecksButInstallsNothing(t *testing.T) {
	world := newInternet(t)
	world.publish(officialLlama, 1, "b1", world.storeLlamaBuild(t, "cpu", "b1"))
	node, clock := newNodeOnline(t, world, hardware.Info{})
	node.manager.updates.Enabled = true
	schedule := newCheckSchedule(clock.now)
	clock.advance(3 * time.Hour)
	node.manager.runDueChecks(t.Context(), schedule)
	node.expectUpdate(t, UpdateNotInstalled, "1", backendinventory.TrustGitHubChecksum)
	if history, err := node.inventory.Read().Installations(t.Context()); err != nil || len(history) != 0 || len(world.downloads) != 0 {
		t.Fatalf("history = %+v (%v), downloads = %q", history, err, world.downloads)
	}
	requests := world.gitHubRequests
	node.manager.runDueChecks(t.Context(), schedule)
	if world.gitHubRequests != requests {
		t.Fatal("the timer checked again at once")
	}

	if _, err := node.manager.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	clock.advance(48 * time.Hour)
	node.manager.runDueChecks(t.Context(), schedule)
	if world.gitHubRequests != requests {
		t.Fatal("the timer checks although management is off")
	}
}
