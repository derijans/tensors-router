package proxy

import (
	"context"
	"net/http"
	"sync"
	"testing"
)

func TestSharedSwitchesNeverTouchResidentDecision(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeLlamaSDCPP}, map[string]string{
		"resident": residentDecisionConfig,
		"chatone":  llamaChatOneConfig,
		"chattwo":  llamaChatTwoConfig,
	})
	runtime, release, _, err := node.service.acquireModelConfigForBackendMode(BackendModeLlamaSDCPP, context.Background(), "resident", "resident.kcpps", readinessText, false)
	if err != nil {
		t.Fatal(err)
	}
	if !node.service.separatePoolOwns(runtime) {
		release()
		t.Fatalf("resident decision config loaded on runtime %s, not in the separate pool", runtime.name)
	}

	codes := alternateSharedChats(node, 4, 6)
	release()

	for _, code := range codes {
		if code != http.StatusOK {
			t.Fatalf("shared chat status codes %v", codes)
		}
	}
	resident := node.factory.onlyBuiltFor("resident")
	if resident.reloads.Load() != 1 || resident.unloads.Load() != 0 || resident.stops.Load() != 0 || resident.lastReload != "resident.kcpps" {
		t.Fatalf("resident runtime touched by shared switches: reloads=%d unloads=%d stops=%d last=%q", resident.reloads.Load(), resident.unloads.Load(), resident.stops.Load(), resident.lastReload)
	}
	if modelID, filename := runtime.state.loadedModel(); modelID != "resident" || filename != "resident.kcpps" {
		t.Fatalf("resident runtime now holds %q/%q", modelID, filename)
	}
}

func alternateSharedChats(node separateLaneNode, workers int, rounds int) []int {
	var mu sync.Mutex
	var codes []int
	var wait sync.WaitGroup
	for worker := range workers {
		wait.Go(func() {
			for round := range rounds {
				modelID := "chatone"
				if (worker+round)%2 == 1 {
					modelID = "chattwo"
				}
				recorder := node.post("/v1/chat/completions", `{"model":"`+modelID+`","messages":[]}`)
				mu.Lock()
				codes = append(codes, recorder.Code)
				mu.Unlock()
			}
		})
	}
	wait.Wait()
	return codes
}

func TestFamilySwitchLeavesResidentEntryMidLoad(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeLlamaSDCPP, BackendModeKobold}, map[string]string{
		"resident": residentDecisionConfig,
		"talker":   koboldChatConfig,
	})
	gate := node.factory.gate("resident")
	residentDone := node.postAsync(pathSystemOne, `{"model":"resident","questions":{}}`)
	resident := node.factory.awaitStartEntered("resident")

	node.mustPost(t, "/v1/chat/completions", `{"model":"talker","messages":[]}`)
	close(gate)

	if recorder := awaitResponse(t, residentDone); recorder.Code != http.StatusOK {
		t.Fatalf("resident request status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if resident.stops.Load() != 0 || resident.unloads.Load() != 0 || resident.reloads.Load() != 1 {
		t.Fatalf("family switch reached the resident entry: stops=%d unloads=%d reloads=%d", resident.stops.Load(), resident.unloads.Load(), resident.reloads.Load())
	}
	if node.poolSize() != 1 {
		t.Fatalf("pool size %d, want the resident entry kept", node.poolSize())
	}
}
