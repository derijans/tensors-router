package backendmanagement

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/backendarchive/archivetest"
	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease"
	"tensors-router/internal/hardware"
)

func confirmed(release string, files ...publishedAsset) ReleaseInstallRequest {
	return ReleaseInstallRequest{BackendID: backendkind.LlamaServer, Confirmed: backendrelease.ConfirmedBuild{ReleaseID: release, FileName: files[0].Name, SHA256: hashesOf(files...), AcceptUnsigned: true}}
}

func (node *node) tryInstallRelease(t *testing.T, request ReleaseInstallRequest) (string, error) {
	t.Helper()
	operation, err := node.manager.InstallRelease(t.Context(), request)
	if err != nil {
		return "", err
	}
	return operation.Progress().InstallationID, node.finish(t, operation, nil)
}

func TestACUDABuildIsInstalledTogetherWithItsRuntime(t *testing.T) {
	world := newInternet(t)
	library := archivetest.Entry{Name: "ggml.dll", Content: "library"}
	build := world.storeLlamaBuild(t, "cuda-12.4", "b2", library)
	cudart := world.storeCUDARuntime(t, "b2", archivetest.Entry{Name: "cudart/cudart64_12.dll", Content: "runtime"}, archivetest.Entry{Name: "cudart/ggml.dll", Content: "library"})
	world.publish(officialLlama, 2, "b2", build, cudart)
	node, _ := newNodeOnline(t, world, nvidiaNode())
	node.check(t)
	world.publish(officialLlama, 3, "b3", world.storeLlamaBuild(t, "cuda-12.4", "b3"), world.storeCUDARuntime(t, "b3"))

	request := confirmed("2", build, cudart)
	request.Activate = true
	id, err := node.tryInstallRelease(t, request)
	if err != nil {
		t.Fatal(err)
	}
	installation := node.installation(t, id)
	node.expectActive(t, installation)
	if installation.Version != "b2" || installation.ReleaseID != "2" || installation.Origin != backendinventory.OriginOfficial || installation.Trust != backendinventory.TrustGitHubChecksum || installation.ReleasePublishedAt.IsZero() {
		t.Errorf("provenance = %+v", installation.Provenance)
	}
	if len(installation.Payloads) != 2 || installation.Payloads[0].SHA256 != hashesOf(build)[0] || installation.Payloads[1].SHA256 != hashesOf(cudart)[0] {
		t.Errorf("payloads = %+v", installation.Payloads)
	}
	files := contentsOf(t, node.folderOf(installation))
	if len(files) != 3 || files[filepath.Join(node.folderOf(installation), "cudart64_12.dll")] != "runtime" {
		t.Errorf("%d files are installed", len(files))
	}
	if !slices.Equal(world.downloads, []string{build.Name, cudart.Name}) {
		t.Errorf("downloads = %q", world.downloads)
	}
	node.expectUpdate(t, UpdateUpToDate, "2", backendinventory.TrustGitHubChecksum)
}

func TestABrokenCompanionInstallsNothing(t *testing.T) {
	for name, test := range map[string]struct {
		runtime archivetest.Entry
		spoil   bool
		refusal string
	}{
		"wrong checksum":               {archivetest.Entry{Name: "cudart64_12.dll", Content: "runtime"}, true, "SHA-256"},
		"changes a file of the build":  {archivetest.Entry{Name: "ggml.dll", Content: "evil"}, false, "different content"},
		"changes the program":          {archivetest.Entry{Name: "llama-server" + programSuffix(), Content: "evil"}, false, "different content"},
		"changes a file in other case": {archivetest.Entry{Name: "GGML.dll", Content: "evil"}, false, "different content"},
	} {
		t.Run(name, func(t *testing.T) {
			if strings.HasSuffix(name, "other case") && programSuffix() == "" {
				t.Skip("file names differ by case on this system")
			}
			world := newInternet(t)
			build := world.storeLlamaBuild(t, "cuda-12.4", "b2", archivetest.Entry{Name: "ggml.dll", Content: "library"})
			cudart := world.storeCUDARuntime(t, "b2", test.runtime)
			world.publish(officialLlama, 2, "b2", build, cudart)
			node, _ := newNodeOnline(t, world, nvidiaNode())
			if test.spoil {
				content := slices.Clone(world.files[cudart.Name])
				content[len(content)-1] ^= 1
				world.files[cudart.Name] = content
			}
			_, err := node.tryInstallRelease(t, confirmed("2", build, cudart))
			if err == nil || !strings.Contains(err.Error(), test.refusal) {
				t.Fatalf("got %v, want a refusal with %q", err, test.refusal)
			}
			node.expectNothingInstalled(t)
		})
	}
}

func (node *node) expectNothingInstalled(t *testing.T) {
	t.Helper()
	history, err := node.inventory.Read().Installations(t.Context())
	if err != nil || len(history) != 0 {
		t.Fatalf("history = %+v (%v)", history, err)
	}
	folders, err := os.ReadDir(node.file.Backend.ManagementDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range folders {
		if left, _ := os.ReadDir(filepath.Join(node.file.Backend.ManagementDir, folder.Name())); folder.Name() != ".signed-feed" && len(left) != 0 {
			t.Errorf("%s still contains %v", folder.Name(), left)
		}
	}
}

func TestInstallsThatWereNotConfirmedDownloadNothing(t *testing.T) {
	world := newInternet(t)
	build := world.storeLlamaBuild(t, "cpu", "b2")
	withoutChecksum := world.storeLlamaBuild(t, "vulkan", "b2")
	withoutChecksum.Digest = ""
	world.publish(officialLlama, 2, "b2", build, withoutChecksum)
	node, _ := newNodeOnline(t, world, hardware.Info{})
	node.check(t)
	change := func(edit func(*backendrelease.ConfirmedBuild)) ReleaseInstallRequest {
		request := confirmed("2", build)
		edit(&request.Confirmed)
		return request
	}
	isInvalid := func(err error) bool {
		var invalid *InvalidRequestError
		return errors.As(err, &invalid)
	}
	for name, test := range map[string]struct {
		request ReleaseInstallRequest
		refused func(error) bool
	}{
		"not accepted":         {change(func(build *backendrelease.ConfirmedBuild) { build.AcceptUnsigned = false }), func(err error) bool { return errors.Is(err, backendrelease.ErrUnsignedNotAccepted) }},
		"no release":           {change(func(build *backendrelease.ConfirmedBuild) { build.ReleaseID = "" }), isInvalid},
		"no file":              {change(func(build *backendrelease.ConfirmedBuild) { build.FileName = "" }), isInvalid},
		"other checksum":       {change(func(build *backendrelease.ConfirmedBuild) { build.SHA256 = []string{strings.Repeat("0", 64)} }), isInvalid},
		"no checksum":          {change(func(build *backendrelease.ConfirmedBuild) { build.FileName = withoutChecksum.Name }), isInvalid},
		"release is not there": {change(func(build *backendrelease.ConfirmedBuild) { build.ReleaseID = "9" }), func(err error) bool { return errors.Is(err, backendrelease.ErrReleaseGone) }},
	} {
		if _, err := node.tryInstallRelease(t, test.request); err == nil || !test.refused(err) {
			t.Errorf("%s = %v", name, err)
		}
	}
	if len(world.downloads) != 0 {
		t.Fatalf("downloads = %q", world.downloads)
	}
}

func TestAReleaseThatLeftTheListIsStillInstalled(t *testing.T) {
	world := newInternet(t)
	build := world.storeLlamaBuild(t, "cpu", "b2")
	world.publish(officialLlama, 2, "b2", build)
	node, _ := newNodeOnline(t, world, hardware.Info{})
	if id, err := node.tryInstallRelease(t, confirmed("2", build)); err != nil || node.installation(t, id).ReleaseID != "2" {
		t.Fatalf("installed %s: %v", id, err)
	}
}

func TestASignedBuildNeedsNoConfirmation(t *testing.T) {
	world := newInternet(t)
	build := world.storeLlamaBuild(t, "cpu", "b2")
	world.publishFeed(t, world.publish(officialLlama, 2, "b2", build))
	node, _ := newNodeOnline(t, world, hardware.Info{})
	id, err := node.tryInstallRelease(t, ReleaseInstallRequest{BackendID: backendkind.LlamaServer, Confirmed: backendrelease.ConfirmedBuild{ReleaseID: "2", FileName: build.Name}})
	if err != nil {
		t.Fatal(err)
	}
	if installation := node.installation(t, id); installation.Trust != backendinventory.TrustSigned || world.gitHubRequests != 0 {
		t.Fatalf("trust = %s after %d requests to GitHub", installation.Trust, world.gitHubRequests)
	}
}

func TestABuildOfAnotherRepository(t *testing.T) {
	world := newInternet(t)
	build := world.store("my-llama.zip", archivetest.Zip(t, archivetest.Entry{Name: "bin/llama-server" + programSuffix(), Content: string(fakeServerProgram(t))}))
	other := world.store("notes.zip", archivetest.Zip(t))
	world.publish("someone/fork", 7, "nightly", build, other)
	node, _ := newNodeOnline(t, world, hardware.Info{})
	fork := backendinventory.Source{BackendID: backendkind.LlamaServer, Kind: backendinventory.SourceGitHub, RepositoryURL: "https://github.com/someone/fork", AssetPattern: "my-*", IncludePrereleases: true}
	if _, err := node.manager.SetSource(t.Context(), fork); err != nil {
		t.Fatal(err)
	}
	world.feed.TakeOffline()
	choices, err := node.manager.Releases(t.Context(), backendkind.LlamaServer)
	if err != nil || len(choices.Releases) != 1 || len(choices.Releases[0].Builds) != 1 || choices.Releases[0].Builds[0].Build.AssetName != build.Name {
		t.Fatalf("choices = %+v (%v)", choices, err)
	}
	if _, err := node.tryInstallRelease(t, confirmed("7", other)); err == nil {
		t.Fatal("a file that does not match the pattern was installed")
	}
	id, err := node.tryInstallRelease(t, confirmed("7", build))
	if err != nil {
		t.Fatal(err)
	}
	if installation := node.installation(t, id); installation.Origin != backendinventory.OriginGitHub || installation.Trust != backendinventory.TrustGitHubChecksum || installation.Build != "my-llama" {
		t.Fatalf("provenance = %+v", installation.Provenance)
	}
}

func TestADirectLinkIsInstalledOnlyWithItsChecksum(t *testing.T) {
	world := newInternet(t)
	program := fakeServerProgram(t)
	file := world.store("llama-server.exe", program)
	node, _ := newNodeOnline(t, world, hardware.Info{})
	installLink := func(digest string) (*Operation, error) {
		source := backendinventory.Source{BackendID: backendkind.LlamaServer, Kind: backendinventory.SourceLink, LinkURL: file.Address, LinkSHA256: digest}
		if _, err := node.manager.SetSource(t.Context(), source); err != nil {
			t.Fatal(err)
		}
		operation, err := node.manager.InstallLink(t.Context(), LinkInstallRequest{BackendID: backendkind.LlamaServer, ConfirmedSHA256: digest, Activate: true})
		return operation, node.finish(t, operation, err)
	}
	if _, err := installLink(strings.Repeat("0", 64)); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("a wrong checksum = %v", err)
	}
	node.expectNothingInstalled(t)
	operation, err := installLink(hexDigest(program))
	if err != nil {
		t.Fatal(err)
	}
	if progress := operation.Progress(); progress.ExpectedBytes != int64(len(program)) || progress.ReceivedBytes != progress.ExpectedBytes {
		t.Errorf("progress = %d of %d bytes", progress.ReceivedBytes, progress.ExpectedBytes)
	}
	installation := node.installation(t, operation.Progress().InstallationID)
	node.expectActive(t, installation)
	if installation.Origin != backendinventory.OriginLink || installation.Trust != backendinventory.TrustOperatorChecksum || installation.SourceURL != file.Address {
		t.Fatalf("provenance = %+v", installation.Provenance)
	}
}
