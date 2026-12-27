package backendmanagement

import (
	"runtime"
	"testing"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease"
	"tensors-router/internal/hardware"
)

const officialKobold = "LostRuins/koboldcpp"

func koboldFileNames(t *testing.T) (regular string, rolling string) {
	t.Helper()
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "koboldcpp.exe", "koboldcpp-rocm.exe"
	case "linux/amd64":
		return "koboldcpp-linux-x64", "koboldcpp-linux-x64-rocm"
	default:
		t.Skipf("the test releases have no builds for %s/%s", runtime.GOOS, runtime.GOARCH)
		return "", ""
	}
}

func (world *internet) storeKobold(t *testing.T, name string, marker string, updated time.Time) publishedAsset {
	t.Helper()
	file := world.store(name, append(append([]byte{}, fakeServerProgram(t)...), marker...))
	file.Updated = updated
	return file
}

func (node *node) checkKobold(t *testing.T, clock *manualClock) UpdateStatus {
	t.Helper()
	clock.advance(2 * time.Minute)
	status, err := node.manager.CheckForUpdate(t.Context(), backendkind.KoboldCPP)
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func (node *node) installFound(t *testing.T, found *backendinventory.FoundRelease) backendinventory.Installation {
	t.Helper()
	operation, err := node.manager.InstallRelease(t.Context(), ReleaseInstallRequest{BackendID: backendkind.KoboldCPP, Activate: true, Confirmed: backendrelease.ConfirmedBuild{
		ReleaseID: found.ReleaseID, FileName: found.Files[0].Name, SHA256: []string{found.Files[0].SHA256}, AcceptUnsigned: true,
	}})
	if err := node.finish(t, operation, err); err != nil {
		t.Fatal(err)
	}
	return node.installation(t, operation.Progress().InstallationID)
}

func (node *node) expectKoboldState(t *testing.T, want UpdateState) {
	t.Helper()
	if status, err := node.manager.UpdateStatus(t.Context(), backendkind.KoboldCPP); err != nil || status.State != want {
		t.Fatalf("state = %s (%v), want %s", status.State, err, want)
	}
}

func TestARollingBuildIsUpdatedWhenItsFileIsReplaced(t *testing.T) {
	regular, rolling := koboldFileNames(t)
	monday, tuesday := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	world := newInternet(t)
	stable := world.publish(officialKobold, 1, "v1", world.storeKobold(t, regular, "stable", monday))
	stable.Prerelease = false
	world.releases[officialKobold] = []publishedRelease{stable}
	world.publish(officialKobold, 2, "rolling", world.storeKobold(t, rolling, "one", monday))
	node, clock := newNodeOnline(t, world, hardware.Info{GPUBackend: hardware.GPUBackendROCm})

	found := node.checkKobold(t, clock).Check.Found
	if found == nil || !found.Rolling || found.ReleaseID != "rolling" || found.Trust != backendinventory.TrustGitHubChecksum {
		t.Fatalf("found = %+v", found)
	}
	first := node.installFound(t, found)
	node.expectKoboldState(t, UpdateUpToDate)
	if node.checkKobold(t, clock).State != UpdateUpToDate {
		t.Fatal("the same file is offered as an update")
	}

	world.republish(officialKobold, "rolling", world.storeKobold(t, rolling, "two", tuesday))
	replaced := node.checkKobold(t, clock)
	if replaced.State != UpdateAvailable || replaced.Check.Found.ReleaseID != first.ReleaseID {
		t.Fatalf("status = %s, found %+v", replaced.State, replaced.Check.Found)
	}
	second := node.installFound(t, replaced.Check.Found)
	if second.Version == first.Version || second.Folder == first.Folder {
		t.Fatalf("both builds are shown as %q in %q", second.Version, second.Folder)
	}
	node.expectKoboldState(t, UpdateUpToDate)

	node.manager.releases.hardware = hardware.NewStatic(hardware.Info{GPUBackend: hardware.GPUBackendVulkan})
	if status := node.checkKobold(t, clock); status.State != UpdateUpToDate || !status.Check.Found.Rolling {
		t.Fatalf("a rolling build in use is not followed on another node: %+v", status)
	}
}

func TestLeavingARollingBuildForgetsItsCheck(t *testing.T) {
	regular, rolling := koboldFileNames(t)
	monday := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	world := newInternet(t)
	stable := world.publish(officialKobold, 1, "v1", world.storeKobold(t, regular, "stable", monday))
	stable.Prerelease = false
	world.releases[officialKobold] = []publishedRelease{stable}
	world.publish(officialKobold, 2, "rolling", world.storeKobold(t, rolling, "one", monday.Add(time.Hour*24*30)))
	node, clock := newNodeOnline(t, world, nvidiaNode())
	stableFound := node.checkKobold(t, clock).Check.Found
	if stableFound.Rolling {
		t.Fatalf("an NVIDIA node was offered %+v", stableFound)
	}
	installed := node.installFound(t, stableFound)

	choices, err := node.manager.Releases(t.Context(), backendkind.KoboldCPP)
	if err != nil || len(choices.Rolling) != 1 {
		t.Fatalf("choices = %+v (%v)", choices, err)
	}
	choice := choices.Rolling[0]
	node.installFound(t, &backendinventory.FoundRelease{ReleaseID: choice.Release.ID, Files: recordedFiles(choice.Builds[0].Files)})
	node.expectKoboldState(t, UpdateNotChecked)
	if status := node.checkKobold(t, clock); status.State != UpdateUpToDate || !status.Check.Found.Rolling {
		t.Fatalf("status = %+v", status)
	}
	node.activate(t, installed)
	node.expectKoboldState(t, UpdateNotChecked)
}
