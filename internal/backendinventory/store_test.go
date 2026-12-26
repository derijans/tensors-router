package backendinventory

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"tensors-router/internal/routerstore/routerstoretest"
)

func openStore(t *testing.T) *Store {
	t.Helper()
	handle := routerstoretest.Open(t, SchemaModule{})
	return NewStore(handle.DB(), handle.Reader())
}

func change(t *testing.T, store *Store, edit func(context.Context, Records) error) {
	t.Helper()
	if err := store.Change(t.Context(), func(records Records) error { return edit(t.Context(), records) }); err != nil {
		t.Fatal(err)
	}
}

func TestAnInstallationIsReadBackAsItWasStored(t *testing.T) {
	store := openStore(t)
	want := Installation{
		ID: "0011aabb", BackendID: "llama-server",
		Provenance: Provenance{
			Version: "b13655", Build: "win-cuda", Origin: OriginOfficial, Trust: TrustSigned,
			SourceURL: "https://example.com/llama.zip", ReleaseID: "77", ReleasePublishedAt: time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC),
		},
		Payloads:   []Payload{{Name: "llama.zip", SHA256: "aa", SizeBytes: 5}, {Name: "cudart.zip", SHA256: "bb", SizeBytes: 6}},
		TreeSHA256: "cc", SizeBytes: 99, Folder: "llama-server/b13655-0011aabb", Executable: "build/llama-server.exe", FileState: FilesReady,
	}
	change(t, store, func(ctx context.Context, records Records) error { return records.AddInstallation(ctx, want) })
	got, err := store.Read().Installation(t.Context(), want.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.InstalledAt.IsZero() || !got.FileStateChangedAt.Equal(got.InstalledAt) {
		t.Fatalf("times = %s, %s", got.InstalledAt, got.FileStateChangedAt)
	}
	got.InstalledAt, got.FileStateChangedAt = time.Time{}, time.Time{}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stored\n got %+v\nwant %+v", got, want)
	}
	if _, err := store.Read().Installation(t.Context(), "ffffffff"); !errors.Is(err, ErrUnknownInstallation) {
		t.Fatalf("unknown installation = %v", err)
	}
}

func addInstallations(t *testing.T, store *Store, ids ...string) {
	t.Helper()
	change(t, store, func(ctx context.Context, records Records) error {
		for _, id := range ids {
			if err := records.AddInstallation(ctx, Installation{ID: id, BackendID: "llama-server"}); err != nil {
				return err
			}
		}
		return nil
	})
}

func TestTheActiveInstallationRemembersThePreviousOne(t *testing.T) {
	store := openStore(t)
	addInstallations(t, store, "00000001", "00000002")
	if _, exists, err := store.Read().Active(t.Context(), "llama-server"); exists || err != nil {
		t.Fatalf("a backend without an installation is active: %v", err)
	}
	for _, step := range []struct{ activate, previous string }{
		{"00000001", ""}, {"00000002", "00000001"}, {"00000002", "00000001"}, {"00000001", "00000002"},
	} {
		change(t, store, func(ctx context.Context, records Records) error {
			return records.SetActive(ctx, "llama-server", step.activate)
		})
		active, _, err := store.Read().Active(t.Context(), "llama-server")
		if err != nil || active.InstallationID != step.activate || active.PreviousInstallationID != step.previous {
			t.Fatalf("active = %+v (%v), want %+v", active, err, step)
		}
	}
	if err := store.Change(t.Context(), func(records Records) error {
		return records.SetActive(t.Context(), "llama-server", "99999999")
	}); err == nil {
		t.Fatal("an installation without a record became active")
	}
}

func TestDeletedFilesStayDeletedInTheHistory(t *testing.T) {
	store := openStore(t)
	addInstallations(t, store, "00000001")
	change(t, store, func(ctx context.Context, records Records) error {
		return records.SetFileState(ctx, "00000001", FilesDeleted)
	})
	if err := store.Read().SetFileState(t.Context(), "00000001", FilesReady); err == nil {
		t.Fatal("deleted files became ready again")
	}
}

func TestEventsArePagedFromTheNewest(t *testing.T) {
	store := openStore(t)
	subject := EventSubject{BackendID: "llama-server", InstallationID: "00000001", Action: ActionInstall}
	var running int64
	change(t, store, func(ctx context.Context, records Records) error {
		for _, detail := range []string{"first", "second", "third"} {
			if err := records.AddEvent(ctx, subject, ResultSucceeded, detail); err != nil {
				return err
			}
		}
		if err := records.AddEvent(ctx, EventSubject{BackendID: "sd-server", Action: ActionInstall}, ResultFailed, "other backend"); err != nil {
			return err
		}
		var err error
		running, err = records.BeginEvent(ctx, subject)
		return err
	})
	newest, err := store.Read().Events(t.Context(), EventPage{BackendID: "llama-server", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	older, err := store.Read().Events(t.Context(), EventPage{BackendID: "llama-server", BeforeID: newest[1].ID, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if details := detailsOf(append(newest, older...)); !slices.Equal(details, []string{"", "third", "second", "first"}) {
		t.Fatalf("events = %q", details)
	}
	open, err := store.Read().RunningEvents(t.Context())
	if err != nil || len(open) != 1 || open[0].ID != running || !open[0].FinishedAt.IsZero() {
		t.Fatalf("running events = %+v (%v)", open, err)
	}
	finish := func(records Records) error {
		return records.FinishEvent(t.Context(), running, ResultFailed, "broken")
	}
	if err := store.Change(t.Context(), finish); err != nil {
		t.Fatal(err)
	}
	if err := store.Change(t.Context(), finish); err == nil {
		t.Fatal("a finished event was rewritten")
	}
}

func detailsOf(events []Event) []string {
	details := make([]string, len(events))
	for index, event := range events {
		details[index] = event.Detail
	}
	return details
}
