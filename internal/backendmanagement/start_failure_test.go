package backendmanagement

import (
	"strings"
	"testing"

	"tensors-router/internal/backendarchive/archivetest"
	"tensors-router/internal/backendinventory"
)

func TestACUDABuildWithoutItsRuntimeIsInstalledAndAFailedStartNamesTheSteps(t *testing.T) {
	world := newInternet(t)
	incomplete := world.storeLlamaBuild(t, "cuda-12.4", "b2", archivetest.Entry{Name: "missing-cuda", Content: "x"})
	world.publish(officialLlama, 2, "b2", incomplete)
	node, _ := newNodeOnline(t, world, nvidiaNode())
	request := confirmed("2", incomplete)
	id, err := node.tryInstallRelease(t, request)
	if err != nil {
		t.Fatalf("the incomplete build cannot be installed: %v", err)
	}
	working := node.install(t, "working")
	node.activate(t, working)

	err = node.tryActivate(t, node.installation(t, id))
	if err == nil || !strings.Contains(err.Error(), "CUDA Toolkit 12.4") || !strings.Contains(err.Error(), "\n2. ") || !strings.Contains(err.Error(), "libcublas.so.12") {
		t.Fatalf("got %v", err)
	}
	node.expectActive(t, working)
	if event := node.expectNewestEvent(t, backendinventory.ActionActivate, backendinventory.ResultFailed); !strings.Contains(event.Detail, "CUDA Toolkit 12.4") {
		t.Fatalf("event detail = %q", event.Detail)
	}
}

func TestAnotherMissingLibraryGetsNoCUDASteps(t *testing.T) {
	world := newInternet(t)
	build := world.storeLlamaBuild(t, "cuda-12.4", "b2", archivetest.Entry{Name: "missing-library", Content: "x"})
	world.publish(officialLlama, 2, "b2", build)
	node, _ := newNodeOnline(t, world, nvidiaNode())
	id, err := node.tryInstallRelease(t, confirmed("2", build))
	if err != nil {
		t.Fatal(err)
	}
	if err := node.tryActivate(t, node.installation(t, id)); err == nil || strings.Contains(err.Error(), "CUDA Toolkit") || !strings.Contains(err.Error(), missingLibraryHint) {
		t.Fatalf("got %v", err)
	}
}
