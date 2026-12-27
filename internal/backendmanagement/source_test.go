package backendmanagement

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendsettings"
	"tensors-router/internal/config"
	"tensors-router/internal/hardware"
)

func (node *node) source(t *testing.T, backendID string) backendinventory.Source {
	t.Helper()
	source, err := node.manager.Source(t.Context(), backendID)
	if err != nil {
		t.Fatal(err)
	}
	source.ChangedAt = time.Time{}
	return source
}

func TestSourcesAreImportedFromTheConfigFileOnce(t *testing.T) {
	digest := strings.Repeat("AB", 32)
	directory := t.TempDir()
	file := nodeConfig(directory)
	file.Updates.BinaryURL, file.Updates.BinarySHA256 = "https://builds.lan/koboldcpp.exe", digest
	file.Updates.LlamaAssetGlob = "llama-*-cpu-*"
	file.Updates.SDCPPRepositoryURL, file.Updates.SDCPPAssetGlob = "https://github.com/someone/sd-fork", "sd-*-vulkan.zip"
	file.Updates.WhisperCPPBinaryURL, file.Updates.WhisperCPPSHA256 = "https://builds.lan/whisper.zip?token=secret", digest
	file.Updates.IncludePrereleases = true
	node := newNodeWithConfig(t, directory, file)
	outcome, err := node.manager.Enable(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []backendinventory.Source{
		{BackendID: backendkind.KoboldCPP, Kind: backendinventory.SourceLink, LinkURL: "https://builds.lan/koboldcpp.exe", LinkSHA256: strings.ToLower(digest), CheckInterval: 24 * time.Hour},
		{BackendID: backendkind.LlamaServer, Kind: backendinventory.SourceOfficial, CheckInterval: 24 * time.Hour},
		{BackendID: backendkind.SDServer, Kind: backendinventory.SourceGitHub, RepositoryURL: "https://github.com/someone/sd-fork", AssetPattern: "sd-*-vulkan.zip", IncludePrereleases: true, CheckInterval: 24 * time.Hour},
		{BackendID: backendkind.WhisperServer, Kind: backendinventory.SourceOfficial, CheckInterval: 24 * time.Hour},
	} {
		if got := node.source(t, want.BackendID); got != want {
			t.Errorf("source\n got %+v\nwant %+v", got, want)
		}
	}
	for _, key := range []string{"updates.llama_asset_glob", "updates.whispercpp_binary_url"} {
		if !slices.Contains(outcome.NotImported, key) {
			t.Errorf("%s is not reported as left out: %q", key, outcome.NotImported)
		}
	}

	chosen := backendinventory.OfficialSource(backendkind.KoboldCPP)
	chosen.CheckInterval = 6 * time.Hour
	if _, err := node.manager.SetSource(t.Context(), chosen); err != nil {
		t.Fatal(err)
	}
	node.enable(t)
	if got := node.source(t, backendkind.KoboldCPP); got != chosen {
		t.Fatalf("enabling again replaced the source by %+v", got)
	}
	file.Updates.BinaryURL = ""
	if _, err := node.manager.ImportAgain(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	if got := node.source(t, backendkind.KoboldCPP); got != chosen {
		t.Fatalf("importing the same source again changed it to %+v", got)
	}
	file.Updates.BinaryRepositoryURL = "https://github.com/someone/koboldcpp"
	if _, err := node.manager.ImportAgain(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	if got := node.source(t, backendkind.KoboldCPP); got.Kind != backendinventory.SourceGitHub {
		t.Fatalf("importing again kept %+v", got)
	}
}

func TestTheDefaultConfigurationUsesOnlyOfficialSources(t *testing.T) {
	for _, configured := range configuredSources(config.Defaults().Updates) {
		if source, notImported := configured.imported(false); source.Kind != backendinventory.SourceOfficial || len(notImported) != 0 {
			t.Errorf("%s = %+v, not imported %q", configured.backendID, source, notImported)
		}
	}
}

func TestSourcesThatCannotBeUsedAreRefused(t *testing.T) {
	node := newEnabledNode(t)
	digest := strings.Repeat("a", 64)
	before := node.source(t, backendkind.LlamaServer)
	for name, source := range map[string]backendinventory.Source{
		"unknown kind":          {Kind: "ftp"},
		"link with half a hash": {Kind: backendinventory.SourceLink, LinkURL: "https://example.com/llama.zip", LinkSHA256: digest[:32]},
		"link over http":        {Kind: backendinventory.SourceLink, LinkURL: "http://example.com/llama.zip", LinkSHA256: digest},
		"link with parameters":  {Kind: backendinventory.SourceLink, LinkURL: "https://example.com/llama.zip?key=1", LinkSHA256: digest},
		"other host":            {Kind: backendinventory.SourceGitHub, RepositoryURL: "https://example.com/owner/name"},
		"broken pattern":        {Kind: backendinventory.SourceGitHub, RepositoryURL: "https://github.com/owner/name", AssetPattern: "llama-[.zip"},
		"checked too often":     {Kind: backendinventory.SourceOfficial, CheckInterval: 59 * time.Minute},
	} {
		source.BackendID = backendkind.LlamaServer
		var invalid *InvalidRequestError
		if _, err := node.manager.SetSource(t.Context(), source); !errors.As(err, &invalid) {
			t.Errorf("%s = %v", name, err)
		}
	}
	if after := node.source(t, backendkind.LlamaServer); after != before {
		t.Fatalf("a refused source was stored: %+v", after)
	}
}

func TestTheOfficialRepositoryIsAlwaysTheOfficialSource(t *testing.T) {
	node := newEnabledNode(t)
	source, err := node.manager.SetSource(t.Context(), backendinventory.Source{BackendID: backendkind.LlamaServer, Kind: backendinventory.SourceGitHub, RepositoryURL: "https://github.com/GGML-org/llama.cpp.git"})
	if err != nil || source.Kind != backendinventory.SourceOfficial || source.RepositoryURL != "" {
		t.Fatalf("source = %+v (%v)", source, err)
	}
}

func TestAnotherSourceForgetsTheOldCheckAndIsRecorded(t *testing.T) {
	world := newInternet(t)
	world.publish(officialLlama, 1, "b1", world.storeLlamaBuild(t, "cpu", "b1"))
	node, _ := newNodeOnline(t, world, hardware.Info{})
	node.check(t)
	fork := backendinventory.Source{BackendID: backendkind.LlamaServer, Kind: backendinventory.SourceGitHub, RepositoryURL: "https://github.com/someone/llama.cpp"}
	if _, err := node.manager.SetSource(t.Context(), fork); err != nil {
		t.Fatal(err)
	}
	event := node.expectNewestEvent(t, backendinventory.ActionChangeSource, backendinventory.ResultSucceeded)
	if !strings.Contains(event.Detail, fork.RepositoryURL) {
		t.Errorf("event detail = %q", event.Detail)
	}
	if status, err := node.manager.UpdateStatus(t.Context(), backendkind.LlamaServer); err != nil || status.State != UpdateNotOffered {
		t.Fatalf("status = %+v (%v)", status, err)
	}
	var invalid *InvalidRequestError
	if _, err := node.manager.CheckForUpdate(t.Context(), backendkind.LlamaServer); !errors.As(err, &invalid) {
		t.Fatalf("checking a fork = %v", err)
	}
	if _, err := node.manager.SetSource(t.Context(), backendinventory.OfficialSource(backendkind.LlamaServer)); err != nil {
		t.Fatal(err)
	}
	if status, err := node.manager.UpdateStatus(t.Context(), backendkind.LlamaServer); err != nil || status.State != UpdateNotChecked {
		t.Fatalf("status = %+v (%v)", status, err)
	}
}

func TestNothingIsAskedOrChangedWhileManagementIsOff(t *testing.T) {
	node := newNode(t, t.TempDir())
	_, checkErr := node.manager.CheckForUpdate(t.Context(), backendkind.LlamaServer)
	_, listErr := node.manager.Releases(t.Context(), backendkind.LlamaServer)
	_, sourceErr := node.manager.SetSource(t.Context(), backendinventory.OfficialSource(backendkind.LlamaServer))
	_, linkErr := node.manager.InstallLink(t.Context(), LinkInstallRequest{BackendID: backendkind.LlamaServer})
	for _, err := range []error{checkErr, listErr, sourceErr, linkErr} {
		if !errors.Is(err, backendsettings.ErrDisabled) {
			t.Errorf("got %v", err)
		}
	}
}
