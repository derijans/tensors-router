package backendrelease

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease/feedtest"
)

type publishedList struct {
	releases       []Release
	tagged         map[string]Release
	requests       int
	taggedRequests int
}

func (published *publishedList) TaggedRelease(_ context.Context, _ string, tag string) (Release, error) {
	published.taggedRequests++
	release, exists := published.tagged[tag]
	if !exists {
		return Release{}, ErrReleaseGone
	}
	return release, nil
}

func (published *publishedList) Releases(context.Context, string) ([]Release, error) {
	published.requests++
	return published.releases, nil
}

func (published *publishedList) Release(_ context.Context, _ string, releaseID string) (Release, error) {
	published.requests++
	release, exists := releaseByID(published.releases, releaseID)
	if !exists {
		return Release{}, ErrReleaseGone
	}
	return release, nil
}

type fixedManifest struct {
	content []byte
	err     error
}

func (manifest fixedManifest) ReadManifest(context.Context, string, Node) ([]byte, error) {
	return manifest.content, manifest.err
}

func releaseOn(day int, assets ...Asset) Release {
	return Release{ID: strconv.Itoa(100 + day), Tag: "v" + strconv.Itoa(day), PublishedAt: time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC), Prerelease: true, Assets: assets}
}

func checkedAsset(name string) Asset {
	return Asset{Name: name, URL: "https://github.com/files/" + name, SHA256: strings.Repeat("a", 64), Size: 10}
}

func signedCopyOf(t *testing.T, kind backendkind.Kind, releases ...Release) []byte {
	t.Helper()
	manifest := SignedManifest{Schema: 1, Repository: kind.OfficialRepositoryURL}
	for _, release := range releases {
		signed := SignedManifestRelease{ID: release.ID, Tag: release.Tag, PublishedAt: release.PublishedAt, Prerelease: release.Prerelease}
		for _, asset := range release.Assets {
			signed.Payloads = append(signed.Payloads, SignedManifestPayload{Name: asset.Name, URL: asset.URL, Length: asset.Size, SHA256: asset.SHA256})
		}
		manifest.Releases = append(manifest.Releases, signed)
	}
	return marshalSignedManifest(t, manifest)
}

func kindOf(t *testing.T, backendID string) backendkind.Kind {
	t.Helper()
	kind, known := backendkind.Lookup(backendID)
	if !known {
		t.Fatalf("unknown backend %s", backendID)
	}
	return kind
}

const (
	llamaCPU    = "llama-b1-bin-win-cpu-x64.zip"
	llamaCUDA   = "llama-b1-bin-win-cuda-12.4-x64.zip"
	llamaCUDART = "cudart-llama-bin-win-cuda-12.4-x64.zip"
	llamaVulkan = "llama-b1-bin-win-vulkan-x64.zip"
)

func TestTheFeedIsAskedFirstAndGitHubOnlyForBuildsItDoesNotHave(t *testing.T) {
	cpu, cuda, cudart := checkedAsset(llamaCPU), checkedAsset(llamaCUDA), checkedAsset(llamaCUDART)
	tests := []struct {
		name      string
		backend   string
		node      Node
		signed    []Asset
		published []Asset
		absent    bool
		files     []string
		trusted   bool
		requests  int
	}{
		{name: "cpu node", backend: backendkind.LlamaServer, node: cpuNode("windows", "amd64"), signed: []Asset{cpu}, published: []Asset{cpu, cuda, cudart}, files: []string{llamaCPU}, trusted: true},
		{name: "gpu node and a cpu build in the feed", backend: backendkind.LlamaServer, node: cudaNode("windows", "amd64", "13.1"), signed: []Asset{cpu}, published: []Asset{cpu, cuda, cudart}, files: []string{llamaCUDA, llamaCUDART}, requests: 1},
		{name: "gpu build in the feed", backend: backendkind.LlamaServer, node: cudaNode("windows", "amd64", "13.1"), signed: []Asset{cuda, cudart}, published: []Asset{cuda, cudart}, files: []string{llamaCUDA, llamaCUDART}, trusted: true},
		{name: "platform missing in the feed", backend: backendkind.LlamaServer, node: cpuNode("windows", "amd64"), absent: true, published: []Asset{cpu}, files: []string{llamaCPU}, requests: 1},
		{name: "no gpu build anywhere", backend: backendkind.LlamaServer, node: cudaNode("windows", "amd64", "13.1"), signed: []Asset{cpu}, published: []Asset{cpu}, files: []string{llamaCPU}, trusted: true, requests: 1},
		{name: "full kobold build for a node without nvidia", backend: backendkind.KoboldCPP, node: cpuNode("windows", "amd64"), signed: []Asset{checkedAsset("koboldcpp.exe")}, files: []string{"koboldcpp.exe"}, trusted: true},
		{name: "kobold without cuda for an nvidia node", backend: backendkind.KoboldCPP, node: cudaNode("linux", "amd64", "13.1"), signed: []Asset{checkedAsset("koboldcpp-linux-x64-nocuda")}, published: []Asset{checkedAsset("koboldcpp-linux-x64")}, files: []string{"koboldcpp-linux-x64"}, requests: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kind := kindOf(t, test.backend)
			signed, published := releaseOn(5, test.signed...), releaseOn(5, test.published...)
			signed.Prerelease, published.Prerelease = kind.FollowsPrereleases, kind.FollowsPrereleases
			feed := fixedManifest{content: signedCopyOf(t, kind, signed)}
			if test.absent {
				feed = fixedManifest{err: ErrPlatformNotInFeed}
			}
			github := &publishedList{releases: []Release{published}}
			offer, err := OfficialSource{Kind: kind, Feed: feed, GitHub: github}.Newest(t.Context(), test.node, "")
			if err != nil {
				t.Fatal(err)
			}
			if names := assetNames(offer.Files); !slices.Equal(names, test.files) || offer.Signed != test.trusted || github.requests != test.requests {
				t.Fatalf("offered %q signed %t after %d requests, want %q signed %t after %d", names, offer.Signed, github.requests, test.files, test.trusted, test.requests)
			}
		})
	}
}

func TestAFeedThatCannotBeTrustedNeverLeadsToGitHub(t *testing.T) {
	kind := kindOf(t, backendkind.LlamaServer)
	trusted := map[string][]byte{"upstreams/llama-server/windows-amd64.json": signedCopyOf(t, kind, releaseOn(5, checkedAsset(llamaCPU)))}
	for name, broken := range map[string]func(*feedtest.Feed){
		"expired":        func(feed *feedtest.Feed) { feed.Publish(t, feedtest.Publication{Version: 6, Expired: true}) },
		"wrongly signed": func(feed *feedtest.Feed) { feed.Publish(t, feedtest.Publication{Version: 6, WronglySigned: true}) },
		"rolled back":    func(feed *feedtest.Feed) { feed.Publish(t, feedtest.Publication{Version: 4}) },
		"withheld":       func(feed *feedtest.Feed) { feed.Publish(t, feedtest.Publication{Version: 6, WithoutDelegation: true}) },
		"unreachable":    func(feed *feedtest.Feed) { feed.TakeOffline() },
	} {
		t.Run(name, func(t *testing.T) {
			feed := feedtest.New(t)
			feed.Publish(t, feedtest.Publication{Version: 5, Manifests: trusted})
			github := &publishedList{releases: []Release{releaseOn(5, checkedAsset(llamaCPU))}}
			source := OfficialSource{Kind: kind, Feed: readerOf(t, feed, feed.Serve(t)), GitHub: github}
			if _, err := source.Newest(t.Context(), feedNode, ""); err != nil {
				t.Fatal(err)
			}
			broken(feed)
			confirmed := ConfirmedBuild{ReleaseID: "105", FileName: llamaCPU, SHA256: []string{strings.Repeat("a", 64)}, AcceptUnsigned: true}
			_, checkErr := source.Newest(t.Context(), feedNode, "")
			_, listErr := source.Choices(t.Context(), feedNode)
			_, installErr := source.Select(t.Context(), feedNode, confirmed)
			if checkErr == nil || listErr == nil || installErr == nil {
				t.Fatalf("check = %v, list = %v, install = %v, want three errors", checkErr, listErr, installErr)
			}
			if github.requests != 0 {
				t.Fatalf("GitHub was asked %d times", github.requests)
			}
		})
	}
}

func TestTheNewestUsableReleaseIsOffered(t *testing.T) {
	cuda, cudart, vulkan := checkedAsset(llamaCUDA), checkedAsset(llamaCUDART), checkedAsset(llamaVulkan)
	unchecked := cuda
	unchecked.SHA256 = ""
	node := cudaNode("windows", "amd64", "13.1")
	node.VulkanAvailable = true
	stable := releaseOn(9)
	stable.Prerelease = false
	tests := []struct {
		name     string
		node     Node
		releases []Release
		release  string
		files    []string
		choice   bool
		reason   string
	}{
		{"newest release has no files", node, []Release{stable, releaseOn(5, cuda, cudart)}, "105", []string{llamaCUDA, llamaCUDART}, false, ""},
		{"newest release is still being uploaded", node, []Release{releaseOn(6, cuda, vulkan), releaseOn(5, cuda, cudart)}, "105", []string{llamaCUDA, llamaCUDART}, false, ""},
		{"newest release has no checksum", node, []Release{releaseOn(6, unchecked, cudart), releaseOn(5, cuda, cudart)}, "105", []string{llamaCUDA, llamaCUDART}, false, ""},
		{"no release has a checksum", node, []Release{releaseOn(6, unchecked, cudart)}, "106", nil, false, "no SHA-256 is published"},
		{"only vulkan builds", node, []Release{releaseOn(6, vulkan), releaseOn(5, vulkan)}, "106", []string{llamaVulkan}, false, "no CUDA build"},
		{"driver version unknown", cudaNode("windows", "amd64", ""), []Release{releaseOn(6, cuda, cudart)}, "106", nil, true, "choose a build"},
		{"no files at all", node, []Release{stable}, "", nil, false, "no release with files"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source := OfficialSource{Kind: kindOf(t, backendkind.LlamaServer), Feed: fixedManifest{err: ErrPlatformNotInFeed}, GitHub: &publishedList{releases: test.releases}}
			offer, err := source.Newest(t.Context(), test.node, "")
			if err != nil {
				t.Fatal(err)
			}
			if names := assetNames(offer.Files); offer.Release.ID != test.release || !slices.Equal(names, test.files) || offer.NeedsChoice != test.choice || !strings.Contains(offer.Reason, test.reason) {
				t.Fatalf("offered release %q with %q, choice %t, reason %q", offer.Release.ID, names, offer.NeedsChoice, offer.Reason)
			}
		})
	}
}

func TestStableOnlyProjectsDoNotOfferPrereleases(t *testing.T) {
	build := "koboldcpp-nocuda.exe"
	stable := releaseOn(5, checkedAsset(build))
	stable.Prerelease = false
	source := OfficialSource{Kind: kindOf(t, backendkind.KoboldCPP), Feed: fixedManifest{err: ErrPlatformNotInFeed}, GitHub: &publishedList{releases: []Release{releaseOn(6, checkedAsset(build)), stable}}}
	offer, err := source.Newest(t.Context(), cpuNode("windows", "amd64"), "")
	if err != nil || offer.Release.ID != stable.ID {
		t.Fatalf("offered %q (%v), want the stable release", offer.Release.ID, err)
	}
}

func TestAnInstallTakesExactlyWhatWasConfirmed(t *testing.T) {
	cpu, cuda, cudart := checkedAsset(llamaCPU), checkedAsset(llamaCUDA), checkedAsset(llamaCUDART)
	replaced := cudart
	replaced.SHA256 = strings.Repeat("b", 64)
	otherCPU := cpu
	otherCPU.SHA256 = strings.Repeat("c", 64)
	shown := strings.Repeat("a", 64)
	unsigned := ConfirmedBuild{ReleaseID: "105", FileName: llamaCUDA, SHA256: []string{shown, shown}, AcceptUnsigned: true}
	change := func(edit func(*ConfirmedBuild)) ConfirmedBuild {
		confirmed := unsigned
		edit(&confirmed)
		return confirmed
	}
	var refusedConfirmation *ConfirmationError
	tests := []struct {
		name      string
		published []Release
		confirmed ConfirmedBuild
		signed    bool
		refused   func(error) bool
	}{
		{name: "a newer release appeared", published: []Release{releaseOn(6, cuda, cudart), releaseOn(5, cuda, cudart)}, confirmed: unsigned},
		{name: "the release is gone", published: []Release{releaseOn(6, cuda, cudart)}, confirmed: unsigned, refused: func(err error) bool { return errors.Is(err, ErrReleaseGone) }},
		{name: "a file was replaced", published: []Release{releaseOn(5, cuda, replaced)}, confirmed: unsigned, refused: func(err error) bool { return errors.As(err, &refusedConfirmation) }},
		{name: "not confirmed", published: []Release{releaseOn(5, cuda, cudart)}, confirmed: change(func(confirmed *ConfirmedBuild) { confirmed.AcceptUnsigned = false }), refused: func(err error) bool { return errors.Is(err, ErrUnsignedNotAccepted) }},
		{name: "confirmed without checksums", published: []Release{releaseOn(5, cuda, cudart)}, confirmed: change(func(confirmed *ConfirmedBuild) { confirmed.SHA256 = nil }), refused: func(err error) bool { return errors.As(err, &refusedConfirmation) }},
		{name: "a file for another platform", published: []Release{releaseOn(5, checkedAsset("llama-b1-bin-ubuntu-x64.tar.gz"))}, confirmed: change(func(confirmed *ConfirmedBuild) {
			confirmed.FileName, confirmed.SHA256 = "llama-b1-bin-ubuntu-x64.tar.gz", []string{shown}
		}), refused: func(err error) bool { return errors.As(err, &refusedConfirmation) }},
		{name: "signed build", confirmed: ConfirmedBuild{ReleaseID: "105", FileName: llamaCPU}, signed: true},
		{name: "signed build with other checksums", confirmed: ConfirmedBuild{ReleaseID: "105", FileName: llamaCPU, SHA256: []string{strings.Repeat("d", 64)}}, refused: func(err error) bool { return errors.As(err, &refusedConfirmation) }},
	}
	kind := kindOf(t, backendkind.LlamaServer)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source := OfficialSource{Kind: kind, Feed: fixedManifest{content: signedCopyOf(t, kind, releaseOn(5, cpu))}, GitHub: &publishedList{releases: test.published}}
			selected, err := source.Select(t.Context(), cudaNode("windows", "amd64", "13.1"), test.confirmed)
			if test.refused != nil {
				if err == nil || !test.refused(err) {
					t.Fatalf("got %v", err)
				}
				return
			}
			if err != nil || selected.Release.ID != "105" || selected.Build.AssetName != test.confirmed.FileName || selected.Signed != test.signed {
				t.Fatalf("selected %+v (%v)", selected, err)
			}
		})
	}

	source := OfficialSource{Kind: kind, Feed: fixedManifest{content: signedCopyOf(t, kind, releaseOn(5, cpu))}, GitHub: &publishedList{releases: []Release{releaseOn(5, otherCPU, cuda, cudart)}}}
	choices, err := source.Choices(t.Context(), cudaNode("windows", "amd64", "13.1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, build := range choices.Releases[0].Builds {
		if contradicted := build.Build.AssetName == llamaCPU; (build.Problem != "") != contradicted || build.Signed {
			t.Errorf("%s: signed %t, problem %q", build.Build.AssetName, build.Signed, build.Problem)
		}
	}
}

func TestChoicesShowTheBuildsOfThisNode(t *testing.T) {
	names := realReleaseNames(t, llamaRelease)
	assets := make([]Asset, len(names))
	for index, name := range names {
		assets[index] = checkedAsset(name)
	}
	kind := kindOf(t, backendkind.LlamaServer)
	signed := releaseOn(5, checkedAsset("llama-b13656-bin-win-cpu-x64.zip"))
	source := OfficialSource{Kind: kind, Feed: fixedManifest{content: signedCopyOf(t, kind, signed)}, GitHub: &publishedList{releases: []Release{releaseOn(5, assets...)}}}
	choices, err := source.Choices(t.Context(), cudaNode("windows", "amd64", "13.1"))
	if err != nil || len(choices.Releases) != 1 {
		t.Fatalf("choices = %+v (%v)", choices, err)
	}
	for _, choice := range choices.Releases[0].Builds {
		name := choice.Build.AssetName
		if choice.Build.OS != "windows" || choice.Build.Architecture != "amd64" || choice.Problem != "" {
			t.Errorf("%s is offered: %+v", name, choice)
		}
		if choice.Recommended != (name == "llama-b13656-bin-win-cuda-12.4-x64.zip") {
			t.Errorf("%s recommended = %t", name, choice.Recommended)
		}
		if choice.Signed != (name == "llama-b13656-bin-win-cpu-x64.zip") {
			t.Errorf("%s signed = %t", name, choice.Signed)
		}
	}
	if len(choices.Releases[0].Builds) != 7 {
		t.Errorf("%d builds are offered", len(choices.Releases[0].Builds))
	}
}

func TestAnotherRepositoryMayUseItsOwnFileNames(t *testing.T) {
	release := releaseOn(5, checkedAsset("my-llama-windows.zip"), checkedAsset("my-llama-linux.zip"), checkedAsset("SHA256SUMS.txt"), checkedAsset(llamaCUDA), checkedAsset(llamaCUDART))
	choices := func(pattern string, includePrereleases bool) []string {
		var names []string
		for _, choice := range ChoicesOfRepository(backendkind.LlamaServer, feedNode, pattern, includePrereleases, []Release{release}) {
			for _, build := range choice.Builds {
				names = append(names, assetNames(build.Files)...)
			}
		}
		return names
	}
	if names := choices("", true); !slices.Equal(names, []string{llamaCUDA, llamaCUDART, "my-llama-windows.zip", "my-llama-linux.zip"}) {
		t.Errorf("without a pattern: %q", names)
	}
	if names := choices("my-*-windows.zip", true); !slices.Equal(names, []string{"my-llama-windows.zip"}) {
		t.Errorf("with a pattern: %q", names)
	}
	if names := choices("llama-*", true); !slices.Equal(names, []string{llamaCUDA, llamaCUDART}) {
		t.Errorf("a pattern for the CUDA build lost its runtime archive: %q", names)
	}
	if names := choices("", false); len(names) != 0 {
		t.Errorf("a prerelease is offered: %q", names)
	}
}
