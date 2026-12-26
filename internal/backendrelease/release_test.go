package backendrelease

import (
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendkind"
)

func releasedOnDay(day int, tag string, names ...string) Release {
	release := Release{ID: tag, Tag: tag, PublishedAt: time.Date(2026, time.December, day, 0, 0, 0, 0, time.UTC)}
	for _, name := range names {
		release.Assets = append(release.Assets, Asset{Name: name})
	}
	return release
}

func TestNewestReleaseWithAUsableBuildIsResolved(t *testing.T) {
	releases := []Release{
		releasedOnDay(1, "b1", "whisper-bin-x64.zip"),
		releasedOnDay(4, "v1.9.6"),
		releasedOnDay(2, "b2", "whisper-bin-x64.zip"),
		releasedOnDay(3, "b3", "whisper-bin-ubuntu-x64.tar.gz"),
	}
	resolved, err := ResolveRelease(releases, ReleaseRequest{BackendID: backendkind.WhisperServer, Node: cpuNode("windows", "amd64")})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Tag != "b2" {
		t.Fatalf("resolved %q, want b2, the newest release with a Windows build", resolved.Tag)
	}
}

func TestAmbiguousNewestReleaseDoesNotFallBackToAnOlderOne(t *testing.T) {
	releases := []Release{
		releasedOnDay(1, "b1", "llama-b1-bin-win-cpu-x64.zip"),
		releasedOnDay(2, "b2", "llama-b2-bin-win-cpu-x64.zip", "llama-b2-bin-win-cpu-arm64.zip"),
	}
	_, err := ResolveRelease(releases, ReleaseRequest{BackendID: backendkind.LlamaServer, AssetGlob: "llama-*-win-*"})
	if err == nil || !strings.Contains(err.Error(), "matched 2") {
		t.Fatalf("got error %v, want the glob to be reported as ambiguous", err)
	}
}

func TestUnusableReleasesReportTheNewestReason(t *testing.T) {
	releases := []Release{
		releasedOnDay(1, "b1", "llama-b1-bin-win-cpu-x64.zip"),
		releasedOnDay(2, "b2", "llama-b2-bin-win-cpu-x64.zip"),
	}
	_, err := ResolveRelease(releases, ReleaseRequest{BackendID: backendkind.LlamaServer, Node: cudaNode("windows", "amd64", "13.1")})
	if err == nil || !strings.Contains(err.Error(), "b2") || !strings.Contains(err.Error(), "no CUDA build") {
		t.Fatalf("got error %v, want the reason of the newest release", err)
	}
}

func TestKoboldFeedWithASingleBuildServesEveryGPU(t *testing.T) {
	tests := []struct {
		asset string
		nodes []Node
	}{
		{"koboldcpp.exe", []Node{cudaNode("windows", "amd64", "13.1"), vulkanNode("windows", "amd64"), rocmNode("windows", "amd64", ""), cpuNode("windows", "amd64")}},
		{"koboldcpp-linux-x64-nocuda", []Node{cudaNode("linux", "amd64", "13.1"), vulkanNode("linux", "amd64"), rocmNode("linux", "amd64", ""), cpuNode("linux", "amd64")}},
	}
	for _, test := range tests {
		for _, node := range test.nodes {
			resolved, err := ResolveRelease([]Release{releasedOnDay(1, "v1", test.asset)}, ReleaseRequest{BackendID: backendkind.KoboldCPP, Node: node})
			if err != nil {
				t.Fatalf("%s on %s: %v", test.asset, node.Accelerator, err)
			}
			if resolved.Payloads[0].Name != test.asset {
				t.Fatalf("resolved %q", resolved.Payloads[0].Name)
			}
		}
	}
}
