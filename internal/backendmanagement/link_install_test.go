package backendmanagement

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendarchive/archivetest"
	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/hardware"
)

const linkedFile = "llama-nightly.zip"

func nightlyBuild(t *testing.T, content string) []byte {
	t.Helper()
	return archivetest.Zip(t,
		archivetest.Entry{Name: "llama-server" + programSuffix(), Content: string(fakeServerProgram(t))},
		archivetest.Entry{Name: "build.txt", Content: content},
	)
}

func (node *node) useLink(t *testing.T, link string, digest string) {
	t.Helper()
	source := backendinventory.Source{BackendID: backendkind.LlamaServer, Kind: backendinventory.SourceLink, LinkURL: link, LinkSHA256: digest}
	if _, err := node.manager.SetSource(t.Context(), source); err != nil {
		t.Fatal(err)
	}
}

func (node *node) installFromLink(t *testing.T, link string, digest string) (backendinventory.Installation, Progress) {
	t.Helper()
	operation, err := node.manager.InstallLink(t.Context(), LinkInstallRequest{BackendID: backendkind.LlamaServer, ConfirmedURL: link, ConfirmedSHA256: digest, AcceptUnchecked: digest == "", Activate: true})
	if err := node.finish(t, operation, err); err != nil {
		t.Fatal(err)
	}
	progress := operation.Progress()
	return node.installation(t, progress.InstallationID), progress
}

func (node *node) expectLinkState(t *testing.T, clock *manualClock, want UpdateState) UpdateStatus {
	t.Helper()
	clock.advance(2 * time.Minute)
	status := node.check(t)
	if status.State != want {
		t.Fatalf("state = %s, found %+v, want %s", status.State, status.Check.Found, want)
	}
	return status
}

func (node *node) expectHistoryLength(t *testing.T, want int) {
	t.Helper()
	history, err := node.inventory.Read().Installations(t.Context())
	if err != nil || len(history) != want {
		t.Fatalf("%d installations (%v), want %d", len(history), err, want)
	}
}

func TestALinkWithoutAChecksumIsInstalledUncheckedAfterAConfirmation(t *testing.T) {
	world := newInternet(t)
	content := nightlyBuild(t, "one")
	link := world.store(linkedFile, content).Address
	world.describeFile(linkedFile, `"one"`, time.Date(2026, 12, 23, 13, 29, 3, 0, time.UTC))
	node, _ := newNodeOnline(t, world, hardware.Info{})
	node.useLink(t, link, "")

	for name, test := range map[string]struct {
		request LinkInstallRequest
		want    error
	}{
		"not accepted":       {LinkInstallRequest{ConfirmedURL: link}, ErrUncheckedNotAccepted},
		"link not confirmed": {LinkInstallRequest{AcceptUnchecked: true}, ErrUncheckedNotAccepted},
		"other link":         {LinkInstallRequest{ConfirmedURL: link + ".zip", AcceptUnchecked: true}, ErrSourceChanged},
		"unexpected hash":    {LinkInstallRequest{ConfirmedURL: link, ConfirmedSHA256: hexDigest(content), AcceptUnchecked: true}, ErrSourceChanged},
	} {
		test.request.BackendID = backendkind.LlamaServer
		if _, err := node.manager.InstallLink(t.Context(), test.request); !errors.Is(err, test.want) {
			t.Errorf("%s = %v, want %v", name, err, test.want)
		}
	}
	if len(world.downloads) != 0 {
		t.Fatalf("downloads = %q", world.downloads)
	}

	installation, _ := node.installFromLink(t, link, "")
	node.expectActive(t, installation)
	received := installation.Payloads[0]
	if installation.Trust != backendinventory.TrustUnchecked || received.SHA256 != hexDigest(content) || received.ETag != `"one"` {
		t.Fatalf("installed %+v", installation)
	}
	wantVersion := "2026-12-23-" + hexDigest(content)[:8]
	if installation.Version != wantVersion || !strings.Contains(installation.Folder, wantVersion) {
		t.Fatalf("version %q in folder %q, want %q", installation.Version, installation.Folder, wantVersion)
	}
}

func TestAChangedFileBehindALinkIsNoticedAndInstalledAgain(t *testing.T) {
	monday, tuesday := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC), time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	for name, test := range map[string]struct {
		before, after         string
		modified, modifiedNow time.Time
	}{
		"etag":          {before: `"one"`, after: `"two"`},
		"last modified": {modified: monday, modifiedNow: tuesday},
		"both":          {before: `"one"`, after: `"two"`, modified: monday, modifiedNow: tuesday},
	} {
		t.Run(name, func(t *testing.T) {
			world := newInternet(t)
			link := world.store(linkedFile, nightlyBuild(t, "one")).Address
			world.describeFile(linkedFile, test.before, test.modified)
			node, clock := newNodeOnline(t, world, hardware.Info{})
			node.useLink(t, link, "")
			node.expectLinkState(t, clock, UpdateNotInstalled)
			first, _ := node.installFromLink(t, link, "")
			node.expectLinkState(t, clock, UpdateUpToDate)

			world.store(linkedFile, nightlyBuild(t, "two"))
			world.describeFile(linkedFile, test.after, test.modifiedNow)
			node.expectLinkState(t, clock, UpdateAvailable)
			second, _ := node.installFromLink(t, link, "")
			if second.ID == first.ID || second.Folder == first.Folder || second.Version == first.Version {
				t.Fatalf("the new file did not get its own installation: %+v", second)
			}
			node.expectLinkState(t, clock, UpdateUpToDate)
			node.activate(t, first)
			node.expectLinkState(t, clock, UpdateNotInUse)
		})
	}
}

func TestTheSameFileIsNotInstalledTwice(t *testing.T) {
	world := newInternet(t)
	content := nightlyBuild(t, "one")
	link := world.store(linkedFile, content).Address
	world.describeFile(linkedFile, `"one"`, time.Time{})
	node, clock := newNodeOnline(t, world, hardware.Info{})
	node.useLink(t, link, "")
	first, _ := node.installFromLink(t, link, "")
	node.runtimes.setRunning(backendkind.LlamaServer)

	world.describeFile(linkedFile, `"uploaded again"`, time.Time{})
	node.expectLinkState(t, clock, UpdateAvailable)
	again, progress := node.installFromLink(t, link, "")
	node.expectHistoryLength(t, 1)
	if again.ID != first.ID || progress.Note == "" {
		t.Fatalf("installed %+v with the note %q", again, progress.Note)
	}
	if running := node.runtimes.RunningBackendInstallations(backendkind.LlamaServer); len(running) != 0 {
		t.Fatalf("the backend in use was restarted for nothing: %+v", running)
	}
	event := node.expectNewestEvent(t, backendinventory.ActionInstall, backendinventory.ResultSucceeded)
	if !strings.Contains(event.Detail, first.Version) {
		t.Errorf("event detail = %q", event.Detail)
	}
	node.expectLinkState(t, clock, UpdateUpToDate)

	node.useLink(t, link, hexDigest(content))
	if checked, _ := node.installFromLink(t, link, hexDigest(content)); checked.ID != first.ID || checked.Trust != backendinventory.TrustOperatorChecksum {
		t.Fatalf("after an admin entered the SHA-256: %+v", checked)
	}
	node.useLink(t, link, "")
	if unchecked, _ := node.installFromLink(t, link, ""); unchecked.Trust != backendinventory.TrustOperatorChecksum {
		t.Fatalf("the compared checksum was forgotten: %+v", unchecked)
	}
}

func TestDamagedFilesAreNotReused(t *testing.T) {
	world := newInternet(t)
	link := world.store(linkedFile, nightlyBuild(t, "one")).Address
	node, _ := newNodeOnline(t, world, hardware.Info{})
	node.useLink(t, link, "")
	first, _ := node.installFromLink(t, link, "")
	writeProgram(t, filepath.Join(node.folderOf(first), "build.txt"), []byte("changed"))
	second, _ := node.installFromLink(t, link, "")
	if second.ID == first.ID {
		t.Fatal("an installation with changed files was used again")
	}
	node.expectActive(t, second)
}

func TestAServerThatSaysNothingLeavesTheStateOpen(t *testing.T) {
	world := newInternet(t)
	link := world.store(linkedFile, nightlyBuild(t, "one")).Address
	node, clock := newNodeOnline(t, world, hardware.Info{})
	node.useLink(t, link, "")
	node.installFromLink(t, link, "")
	node.expectLinkState(t, clock, UpdateUnknownVersion)
	world.store(linkedFile, nightlyBuild(t, "a longer build"))
	node.expectLinkState(t, clock, UpdateAvailable)
}

func TestALinkToAGitHubReleaseIsComparedByItsPublishedChecksum(t *testing.T) {
	world := newInternet(t)
	const repository = "someone/llama"
	file := world.store(linkedFile, nightlyBuild(t, "one"))
	world.publish(repository, 5, "nightly", file)
	world.describeFile(linkedFile, `"one"`, time.Time{})
	link := "https://github.com/" + repository + "/releases/download/nightly/" + linkedFile
	node, clock := newNodeOnline(t, world, hardware.Info{})
	node.useLink(t, link, "")
	first, _ := node.installFromLink(t, link, "")
	downloads := len(world.downloads)
	if status := node.expectLinkState(t, clock, UpdateUpToDate); status.Check.Found.Files[0].SHA256 != first.Payloads[0].SHA256 {
		t.Fatalf("found %+v", status.Check.Found)
	}
	world.republish(repository, "nightly", world.store(linkedFile, nightlyBuild(t, "two")))
	node.expectLinkState(t, clock, UpdateAvailable)
	if len(world.downloads) != downloads {
		t.Fatalf("the check opened the file: %q", world.downloads)
	}

	world.refuseGitHubUntil(clock.now.Add(time.Hour))
	world.describeFile(linkedFile, `"two"`, time.Time{})
	node.expectLinkState(t, clock, UpdateAvailable)
	if len(world.downloads) == downloads {
		t.Fatal("without GitHub's answer the file itself must be asked")
	}
}

func TestAnInstallationOfAnOlderRouterIsStillCompared(t *testing.T) {
	world := newInternet(t)
	content := nightlyBuild(t, "one")
	link := world.store(linkedFile, content).Address
	world.describeFile(linkedFile, `"one"`, time.Time{})
	node, clock := newNodeOnline(t, world, hardware.Info{})
	node.useLink(t, link, hexDigest(content))
	first, _ := node.installFromLink(t, link, hexDigest(content))
	storedByVersion0731 := `[{"name":"` + linkedFile + `","sha256":"` + hexDigest(content) + `","size_bytes":` + "1" + `}]`
	if _, err := node.handle.DB().ExecContext(t.Context(), `UPDATE backend_installations SET payloads = ?, version = '' WHERE id = ?`, storedByVersion0731, first.ID); err != nil {
		t.Fatal(err)
	}
	node.expectLinkState(t, clock, UpdateAvailable)
	again, _ := node.installFromLink(t, link, hexDigest(content))
	if again.ID != first.ID {
		t.Fatalf("the same file was installed twice: %+v", again)
	}
	node.expectLinkState(t, clock, UpdateUpToDate)
}

func TestALinkThatIsGoneIsAFailedCheck(t *testing.T) {
	world := newInternet(t)
	node, _ := newNodeOnline(t, world, hardware.Info{})
	node.useLink(t, downloadAddress+"gone.zip", "")
	status, err := node.manager.CheckForUpdate(t.Context(), backendkind.LlamaServer)
	if err == nil || status.State != UpdateCheckFailed || !strings.Contains(status.Check.Error, "404") {
		t.Fatalf("status = %+v (%v)", status, err)
	}
}
