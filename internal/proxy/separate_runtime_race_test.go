package proxy

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestSeparatePoolDoesNotEvictEntryMidAcquire(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeKobold}, map[string]string{
		"gated":     koboldSeparateEmbeddingsConfig,
		"bystander": koboldSeparateEmbeddingsConfig,
	}, withSeparateLimit(1))
	gate := node.factory.gate("gated")
	gatedDone := node.postAsync("/v1/embeddings", `{"model":"gated","input":"x"}`)
	gated := node.factory.awaitStartEntered("gated")

	node.mustPost(t, "/v1/embeddings", `{"model":"bystander","input":"y"}`)
	close(gate)

	if recorder := awaitResponse(t, gatedDone); recorder.Code != http.StatusOK {
		t.Fatalf("gated request status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if gated.stops.Load() != 0 || gated.reloads.Load() != 1 {
		t.Fatalf("entry evicted mid-acquire: stops=%d reloads=%d", gated.stops.Load(), gated.reloads.Load())
	}
	entries := node.service.separatePool.snapshot()
	if len(entries) != 1 || entries[0].runtime.backend != Backend(gated) {
		t.Fatalf("pool did not trim back to the gated entry: %v", node.factory.builtNames())
	}
	if bystander := node.factory.onlyBuiltFor("bystander"); bystander.stops.Load() != 1 {
		t.Fatalf("over-cap entry was not torn down after the pin released: stops=%d", bystander.stops.Load())
	}
}

func TestSeparateTriggerSkipsEntryMidAcquire(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeKobold}, map[string]string{
		"gated":  `{"backend_mode":"kobold","nomodel":true,"model":[],"embeddingsmodel":"C:/models/embed.gguf","run_embed_separate":true,"router_unload_policy":"text"}`,
		"talker": koboldChatConfig,
	})
	gate := node.factory.gate("gated")
	gatedDone := node.postAsync("/v1/embeddings", `{"model":"gated","input":"x"}`)
	gated := node.factory.awaitStartEntered("gated")

	node.mustPost(t, "/v1/chat/completions", `{"model":"talker","messages":[]}`)
	close(gate)

	if recorder := awaitResponse(t, gatedDone); recorder.Code != http.StatusOK {
		t.Fatalf("gated request status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if gated.stops.Load() != 0 || gated.reloads.Load() != 1 || gated.served.count("/v1/embeddings") != 1 {
		t.Fatalf("trigger tore the entry down mid-acquire: stops=%d reloads=%d served=%d", gated.stops.Load(), gated.reloads.Load(), gated.served.count("/v1/embeddings"))
	}
	if node.poolSize() != 1 {
		t.Fatalf("pool size %d, want the gated entry kept", node.poolSize())
	}
}

func TestCloseDrainsPoolWhileAcquiring(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeKobold}, map[string]string{
		"gated":     koboldSeparateEmbeddingsConfig,
		"latecomer": koboldSeparateEmbeddingsConfig,
	})
	gate := node.factory.gate("gated")
	gatedDone := node.postAsync("/v1/embeddings", `{"model":"gated","input":"x"}`)
	gated := node.factory.awaitStartEntered("gated")

	if err := node.service.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	close(gate)
	recorder := awaitResponse(t, gatedDone)

	if recorder.Code == http.StatusOK {
		t.Fatalf("request finished on a drained pool entry: body=%s", recorder.Body.String())
	}
	if gated.stops.Load() != 1 || node.poolSize() != 0 {
		t.Fatalf("drained entry left running or pooled: stops=%d pool=%d", gated.stops.Load(), node.poolSize())
	}
	_, release, _, err := node.service.acquireModelConfigForBackendMode(BackendModeKobold, context.Background(), "latecomer", "latecomer.kcpps", readinessEmbeddings, false)
	if err == nil {
		release()
		t.Fatalf("closed pool accepted a new entry: %v", node.factory.builtNames())
	}
	if node.poolSize() != 0 {
		t.Fatalf("closed pool holds %d entries", node.poolSize())
	}
}

func TestConcurrentFirstRequestsShareOneResidentEntry(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeKobold}, map[string]string{"shared": koboldSeparateEmbeddingsConfig})
	var wait sync.WaitGroup
	codes := make([]int, 8)
	for index := range codes {
		wait.Go(func() { codes[index] = node.post("/v1/embeddings", `{"model":"shared","input":"x"}`).Code })
	}
	wait.Wait()

	for _, code := range codes {
		if code != http.StatusOK {
			t.Fatalf("status codes %v", codes)
		}
	}
	entry := node.factory.onlyBuiltFor("shared")
	if entry.reloads.Load() != 1 || node.poolSize() != 1 {
		t.Fatalf("concurrent first requests reloads=%d pool=%d, want one shared entry", entry.reloads.Load(), node.poolSize())
	}
}

func TestIdleUnloadOfResidentEntryRacesAcquire(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeKobold}, map[string]string{
		"sleepy": `{"backend_mode":"kobold","nomodel":true,"model":[],"embeddingsmodel":"C:/models/embed.gguf","run_embed_separate":true,"router_idle_unload_seconds":1}`,
	})
	clock := &idleTestClock{}
	clock.advance(time.Hour)
	node.service.idleUnloads.now = clock.now
	ctx, stopSweeping := context.WithCancel(context.Background())
	var sweeper sync.WaitGroup
	sweeper.Go(func() {
		for ctx.Err() == nil {
			node.service.idleUnloads.sweep(ctx)
		}
	})

	var codes []int
	for range 20 {
		codes = append(codes, node.post("/v1/embeddings", `{"model":"sleepy","input":"x"}`).Code)
	}
	stopSweeping()
	sweeper.Wait()

	for _, code := range codes {
		if code != http.StatusOK {
			t.Fatalf("status codes %v", codes)
		}
	}
	node.mustPost(t, "/v1/embeddings", `{"model":"sleepy","input":"x"}`)
	if entry := node.factory.onlyBuiltFor("sleepy"); entry.stops.Load() != 0 || node.poolSize() != 1 {
		t.Fatalf("idle unload tore the entry down instead of unloading in place: stops=%d pool=%d", entry.stops.Load(), node.poolSize())
	}
}
