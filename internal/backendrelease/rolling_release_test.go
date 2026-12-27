package backendrelease

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendkind"
)

const koboldROCm = "koboldcpp-linux-x64-rocm"

func digestOf(character string) string { return strings.Repeat(character, 64) }

func rollingFile(name string, day int, character string) Asset {
	file := checkedAsset(name)
	file.SHA256, file.UpdatedAt = digestOf(character), time.Date(2026, 12, day, 13, 29, 0, 0, time.UTC)
	return file
}

func rollingRelease(files ...Asset) Release {
	return Release{ID: "303517391", Tag: "rolling", PublishedAt: time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC), Prerelease: true, Assets: files}
}

func stableRelease(day int, names ...string) Release {
	files := make([]Asset, len(names))
	for index, name := range names {
		files[index] = checkedAsset(name)
	}
	release := releaseOn(day, files...)
	release.Prerelease = false
	return release
}

func koboldSource(t *testing.T, github *publishedList) OfficialSource {
	t.Helper()
	kind := kindOf(t, backendkind.KoboldCPP)
	return OfficialSource{Kind: kind, Feed: fixedManifest{content: signedCopyOf(t, kind, stableRelease(21, "koboldcpp-linux-x64"))}, GitHub: github}
}

func regularKobold() []Release {
	return []Release{stableRelease(21, "koboldcpp-linux-x64", "koboldcpp-linux-x64-nocuda", "koboldcpp-linux-x64-oldpc", "koboldcpp.exe")}
}

func TestTheRollingROCmBuildIsRecommendedOnlyForROCm(t *testing.T) {
	rolling := map[string]Release{"rolling": rollingRelease(rollingFile("koboldcpp-linux-x64", 23, "b"), rollingFile("koboldcpp-linux-x64-nocuda", 23, "c"), rollingFile(koboldROCm, 22, "d"))}
	withoutChecksum := rollingFile(koboldROCm, 23, "d")
	withoutChecksum.SHA256 = ""
	tests := []struct {
		name    string
		node    Node
		rolling map[string]Release
		version string
		file    string
		signed  bool
		asked   int
	}{
		{"rocm", rocmNode("linux", "amd64", "10.1"), rolling, "rolling-2026-12-22-dddddddd", koboldROCm, false, 1},
		{"rocm of an unknown version", rocmNode("linux", "amd64", ""), rolling, "rolling-2026-12-22-dddddddd", koboldROCm, false, 1},
		{"nvidia", cudaNode("linux", "amd64", "13.1"), rolling, "v21", "koboldcpp-linux-x64", true, 0},
		{"vulkan", vulkanNode("linux", "amd64"), rolling, "v21", "koboldcpp-linux-x64", true, 0},
		{"no gpu", cpuNode("linux", "amd64"), rolling, "v21", "koboldcpp-linux-x64", true, 0},
		{"rocm while the rolling release is gone", rocmNode("linux", "amd64", "10.1"), nil, "v21", "koboldcpp-linux-x64-nocuda", false, 1},
		{"rocm without a checksum", rocmNode("linux", "amd64", "10.1"), map[string]Release{"rolling": rollingRelease(withoutChecksum)}, "v21", "koboldcpp-linux-x64-nocuda", false, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			github := &publishedList{releases: regularKobold(), tagged: test.rolling}
			offer, err := koboldSource(t, github).Newest(t.Context(), test.node, "")
			if err != nil {
				t.Fatal(err)
			}
			if offer.Release.Tag != test.version || !slices.Equal(assetNames(offer.Files), []string{test.file}) || offer.Signed != test.signed || github.taggedRequests != test.asked {
				t.Fatalf("offered %s %q signed %t after %d requests for the rolling release", offer.Release.Tag, assetNames(offer.Files), offer.Signed, github.taggedRequests)
			}
		})
	}
}

func TestARegularROCmBuildComesBeforeTheRollingOne(t *testing.T) {
	regular := []Release{stableRelease(25, "koboldcpp-linux-x64-nocuda", koboldROCm)}
	github := &publishedList{releases: regular, tagged: map[string]Release{"rolling": rollingRelease(rollingFile(koboldROCm, 26, "d"))}}
	source, node := koboldSource(t, github), rocmNode("linux", "amd64", "10.1")
	offer, err := source.Newest(t.Context(), node, "")
	if err != nil || offer.Release.Rolling || offer.Files[0].Name != koboldROCm {
		t.Fatalf("offered %+v (%v)", offer, err)
	}
	if choices, err := source.Choices(t.Context(), node); err != nil || len(choices.Rolling) != 0 {
		t.Fatalf("the rolling build is listed next to a regular one: %+v (%v)", choices.Rolling, err)
	}
}

func TestARollingBuildInUseIsFollowedOnEveryNode(t *testing.T) {
	github := &publishedList{releases: regularKobold(), tagged: map[string]Release{"rolling": rollingRelease(rollingFile(koboldROCm, 23, "e"))}}
	source := koboldSource(t, github)
	offer, err := source.Newest(t.Context(), vulkanNode("linux", "amd64"), koboldROCm)
	if err != nil || !offer.Release.Rolling || offer.Files[0].SHA256 != digestOf("e") || !offer.Installable() {
		t.Fatalf("offered %+v (%v)", offer, err)
	}
	offer, err = source.Newest(t.Context(), vulkanNode("linux", "amd64"), "koboldcpp-linux-x64-gone")
	if err != nil || offer.Release.Rolling || !offer.Signed {
		t.Fatalf("a file that left the rolling release leads to %+v (%v)", offer, err)
	}
}

func TestRollingBuildsAreListedWhenNoRegularReleaseHasThem(t *testing.T) {
	files := []Asset{rollingFile("koboldcpp-linux-x64", 23, "b"), rollingFile("koboldcpp-linux-x64-nocuda", 23, "c"), rollingFile(koboldROCm, 23, "d"), rollingFile("koboldcpp.exe", 23, "e"), rollingFile("koboldcpp-arm64.exe", 2, "f")}
	for _, test := range []struct {
		node        Node
		rolling     []string
		recommended string
	}{
		{rocmNode("linux", "amd64", "10.1"), []string{koboldROCm}, koboldROCm},
		{cudaNode("linux", "amd64", "13.1"), []string{koboldROCm}, "koboldcpp-linux-x64"},
		{cpuNode("linux", "amd64"), []string{koboldROCm}, "koboldcpp-linux-x64-nocuda"},
		{cudaNode("windows", "amd64", "13.1"), nil, "koboldcpp.exe"},
		{cpuNode("windows", "arm64"), []string{"koboldcpp-arm64.exe"}, "koboldcpp-arm64.exe"},
	} {
		t.Run(test.node.platform()+" "+test.node.Accelerator, func(t *testing.T) {
			github := &publishedList{releases: regularKobold(), tagged: map[string]Release{"rolling": rollingRelease(files...)}}
			choices, err := koboldSource(t, github).Choices(t.Context(), test.node)
			if err != nil {
				t.Fatal(err)
			}
			var rolling, recommended []string
			for _, choice := range choices.Rolling {
				rolling = append(rolling, choice.Builds[0].Build.AssetName)
			}
			for _, choice := range slices.Concat(choices.Releases, choices.Rolling) {
				for _, build := range choice.Builds {
					if build.Recommended {
						recommended = append(recommended, build.Build.AssetName)
					}
				}
			}
			if !slices.Equal(rolling, test.rolling) || !slices.Equal(recommended, []string{test.recommended}) {
				t.Fatalf("rolling %q, recommended %q", rolling, recommended)
			}
		})
	}
}

func TestARollingBuildIsInstalledOnlyAsItWasShown(t *testing.T) {
	github := &publishedList{releases: regularKobold(), tagged: map[string]Release{"rolling": rollingRelease(rollingFile(koboldROCm, 23, "d"))}}
	source := koboldSource(t, github)
	shown := ConfirmedBuild{ReleaseID: "rolling", FileName: koboldROCm, SHA256: []string{digestOf("d")}, AcceptUnsigned: true}
	node := cudaNode("linux", "amd64", "13.1")
	selected, err := source.Select(t.Context(), node, shown)
	if err != nil || selected.Signed || selected.Release.Tag != "rolling-2026-12-23-dddddddd" || !selected.Release.PublishedAt.Equal(time.Date(2026, 12, 23, 13, 29, 0, 0, time.UTC)) {
		t.Fatalf("selected %+v (%v)", selected, err)
	}

	var refused *ConfirmationError
	unconfirmed, withoutDigest, otherSystem := shown, shown, shown
	unconfirmed.AcceptUnsigned, withoutDigest.SHA256, otherSystem.FileName = false, nil, "koboldcpp.exe"
	if _, err := source.Select(t.Context(), node, unconfirmed); !errors.Is(err, ErrUnsignedNotAccepted) {
		t.Errorf("not accepted = %v", err)
	}
	if _, err := source.Select(t.Context(), node, withoutDigest); !errors.As(err, &refused) {
		t.Errorf("without a SHA-256 = %v", err)
	}
	if _, err := source.Select(t.Context(), node, otherSystem); !errors.Is(err, ErrReleaseGone) {
		t.Errorf("a file that is not there = %v", err)
	}
	github.tagged["rolling"] = rollingRelease(rollingFile(koboldROCm, 24, "e"))
	if _, err := source.Select(t.Context(), node, shown); !errors.As(err, &refused) || !strings.Contains(err.Error(), "changed since they were shown") {
		t.Errorf("a replaced file = %v", err)
	}
}
