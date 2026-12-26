package proxy

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tensors-router/internal/backendlaunch"
)

const llamaImageConfig = `{"backend_mode":"llama_sdcpp","sdmodel":"C:/models/dream.safetensors"}`

func TestReplacementLetsTheRunningRequestFinishOnTheOldBackend(t *testing.T) {
	node := newReplacementNode(t, BackendModeKobold, time.Minute, map[string]string{"chat": koboldChatConfig})
	oldBackend := node.installations.install("v1", installationHoldsWork)
	newBackend := node.installations.install("v2")
	node.use(backendIDKoboldCPP, oldBackend)
	running := node.postAsync(chatRequestPath, "chat")
	node.installations.awaitAnswering("v1")

	replaced := node.replaceAsync(t.Context(), backendIDKoboldCPP, newBackend)
	node.awaitWaiters(backendIDKoboldCPP, 1)
	waiting := node.postAsync(chatRequestPath, "chat")
	node.awaitWaiters(backendIDKoboldCPP, 2)
	node.expectSelected(backendIDKoboldCPP, oldBackend)
	node.expectRunning(backendIDKoboldCPP, oldBackend)
	node.installations.unmark("v1", installationHoldsWork)

	expectServedBy(t, running, oldBackend)
	if err := awaitWithin(t, "the replacement", replaced); err != nil {
		t.Fatal(err)
	}
	expectServedBy(t, waiting, newBackend)
	node.expectSelected(backendIDKoboldCPP, newBackend)
	node.expectRunning(backendIDKoboldCPP, newBackend)
	if node.saved.Load() != 1 {
		t.Fatalf("installation saved %d times, want once", node.saved.Load())
	}
}

func TestBackendThatDoesNotStartIsRolledBackAndTheOldOneServesTheWaitingRequest(t *testing.T) {
	node := newReplacementNode(t, BackendModeKobold, time.Minute, map[string]string{"chat": koboldChatConfig})
	oldBackend := node.installations.install("v1", installationHoldsWork)
	node.use(backendIDKoboldCPP, oldBackend)
	running := node.postAsync(chatRequestPath, "chat")
	node.installations.awaitAnswering("v1")

	replaced := node.replaceAsync(t.Context(), backendIDKoboldCPP, node.installations.install("v2", brokenInstallation))
	node.awaitWaiters(backendIDKoboldCPP, 1)
	waiting := node.postAsync(chatRequestPath, "chat")
	node.awaitWaiters(backendIDKoboldCPP, 2)
	node.installations.unmark("v1", installationHoldsWork)

	expectServedBy(t, running, oldBackend)
	var replacementErr *backendlaunch.ReplacementError
	if err := awaitWithin(t, "the replacement", replaced); !errors.As(err, &replacementErr) || replacementErr.RollbackError != nil {
		t.Fatalf("replacement returned %v, want a failure with a clean rollback", err)
	}
	expectServedBy(t, waiting, oldBackend)
	node.expectSelected(backendIDKoboldCPP, oldBackend)
	node.expectRunning(backendIDKoboldCPP, oldBackend)
	if node.saved.Load() != 0 {
		t.Fatal("a backend that did not start was saved as active")
	}
}

func TestStartsFromOtherRequestsNeverBringTheOldBackendBack(t *testing.T) {
	node := newReplacementNode(t, BackendModeKobold, time.Minute, nil)
	oldBackend := node.installations.install("v1")
	newBackend := node.installations.install("v2")
	node.use(backendIDKoboldCPP, oldBackend)
	stopStarting := startBackendContinuously(t, node, BackendModeKobold)
	awaitCondition(t, "the old backend runs", func() bool { return len(node.installations.launches()) == 1 })

	if err := node.service.ReplaceBackend(t.Context(), backendIDKoboldCPP, node.switchTo(backendIDKoboldCPP, newBackend)); err != nil {
		t.Fatal(err)
	}
	stopStarting()

	if launches := node.installations.launches(); !slices.Equal(launches, []string{"v1", "v2"}) {
		t.Fatalf("launches = %v, want the old backend once and then only the new one", launches)
	}
	node.expectRunning(backendIDKoboldCPP, newBackend)
}

func TestStartsFromOtherRequestsNeverMeetABackendThatIsRolledBack(t *testing.T) {
	node := newReplacementNode(t, BackendModeKobold, time.Minute, nil)
	oldBackend := node.installations.install("v1")
	node.use(backendIDKoboldCPP, oldBackend)
	stopStarting := startBackendContinuously(t, node, BackendModeKobold)
	awaitCondition(t, "the old backend runs", func() bool { return len(node.installations.launches()) == 1 })

	err := node.service.ReplaceBackend(t.Context(), backendIDKoboldCPP, node.switchTo(backendIDKoboldCPP, node.installations.install("v2", brokenInstallation)))
	stopStarting()

	if err == nil {
		t.Fatal("a broken backend was accepted")
	}
	node.expectRunning(backendIDKoboldCPP, oldBackend)
}

func startBackendContinuously(t *testing.T, node *replacementNode, mode string) (stop func()) {
	t.Helper()
	var stopped atomic.Bool
	var starters sync.WaitGroup
	for range 4 {
		starters.Go(func() {
			for !stopped.Load() {
				release, err := node.service.leaseBackendFamily(t.Context(), mode)
				if err != nil {
					t.Errorf("a request could not start its backend: %v", err)
					return
				}
				release()
			}
		})
	}
	return func() {
		stopped.Store(true)
		starters.Wait()
	}
}

func TestReplacingTheImageBackendDoesNotHoldUpTextRequests(t *testing.T) {
	node := newReplacementNode(t, BackendModeLlamaSDCPP, time.Minute, map[string]string{"dream": llamaImageConfig, "chat": llamaChatOneConfig})
	oldImageBackend := node.installations.install("sd-v1", installationHoldsWork)
	newImageBackend := node.installations.install("sd-v2")
	textBackend := node.installations.install("llama-v1")
	node.use(backendIDSDServer, oldImageBackend)
	node.use(backendIDLlamaServer, textBackend)
	image := node.postAsync(imageRequestPath, "dream-dream")
	node.installations.awaitAnswering("sd-v1")
	replaced := node.replaceAsync(t.Context(), backendIDSDServer, newImageBackend)
	node.awaitWaiters(backendIDSDServer, 1)

	expectServedBy(t, node.postAsync(chatRequestPath, "chat"), textBackend)
	node.expectRunning(backendIDSDServer, oldImageBackend)
	node.installations.unmark("sd-v1", installationHoldsWork)

	expectServedBy(t, image, oldImageBackend)
	if err := awaitWithin(t, "the replacement", replaced); err != nil {
		t.Fatal(err)
	}
	expectServedBy(t, node.postAsync(imageRequestPath, "dream-dream"), newImageBackend)
}

func TestReplacementThatStopsWaitingChangesNothing(t *testing.T) {
	stops := map[string]struct {
		drainTimeout time.Duration
		stop         func(node *replacementNode, cancel context.CancelFunc)
		want         error
	}{
		"cancelled":      {time.Minute, func(_ *replacementNode, cancel context.CancelFunc) { cancel() }, context.Canceled},
		"router drains":  {time.Minute, func(node *replacementNode, _ context.CancelFunc) { node.service.BeginDrain() }, ErrRouterDraining},
		"requests go on": {300 * time.Millisecond, func(*replacementNode, context.CancelFunc) {}, ErrBackendStillBusy},
		"router shutdown": {time.Minute, func(node *replacementNode, _ context.CancelFunc) {
			_ = node.service.backendReplacer.close(context.Background())
		}, ErrRouterDraining},
	}
	for name, testCase := range stops {
		t.Run(name, func(t *testing.T) {
			node := newReplacementNode(t, BackendModeKobold, testCase.drainTimeout, map[string]string{"chat": koboldChatConfig})
			oldBackend := node.installations.install("v1", installationHoldsWork)
			node.use(backendIDKoboldCPP, oldBackend)
			running := node.postAsync(chatRequestPath, "chat")
			node.installations.awaitAnswering("v1")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			replaced := node.replaceAsync(ctx, backendIDKoboldCPP, node.installations.install("v2"))
			if testCase.want != ErrBackendStillBusy {
				node.awaitWaiters(backendIDKoboldCPP, 1)
			}

			testCase.stop(node, cancel)

			if err := awaitWithin(t, "the replacement", replaced); !errors.Is(err, testCase.want) {
				t.Fatalf("replacement returned %v, want %v", err, testCase.want)
			}
			node.awaitWaiters(backendIDKoboldCPP, 0)
			node.expectSelected(backendIDKoboldCPP, oldBackend)
			node.installations.unmark("v1", installationHoldsWork)
			expectServedBy(t, running, oldBackend)
			expectServedBy(t, node.postAsync(chatRequestPath, "chat"), oldBackend)
			if launches := node.installations.launches(); !slices.Equal(launches, []string{"v1"}) {
				t.Fatalf("launches = %v, want the old backend untouched", launches)
			}
		})
	}
}

func TestReplacementThatHasBegunFinishesDespiteCancelAndShutdown(t *testing.T) {
	node := newReplacementNode(t, BackendModeKobold, time.Minute, nil)
	newBackend := node.installations.install("v2", installationHoldsLoad)
	node.use(backendIDKoboldCPP, node.installations.install("v1"))
	release, err := node.service.leaseBackendFamily(t.Context(), BackendModeKobold)
	if err != nil {
		t.Fatal(err)
	}
	release()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	replaced := node.replaceAsync(ctx, backendIDKoboldCPP, newBackend)
	awaitCondition(t, "the new backend is launched", func() bool { return slices.Contains(node.installations.launches(), "v2") })

	cancel()
	closed := make(chan error, 1)
	go func() { closed <- node.service.backendReplacer.close(context.Background()) }()
	awaitCondition(t, "the shutdown reached the replacer", func() bool { return node.service.backendReplacer.untilDrain.Err() != nil })
	select {
	case err := <-closed:
		t.Fatalf("shutdown did not wait for a replacement that had begun: %v", err)
	case err := <-replaced:
		t.Fatalf("the replacement ended before its backend was up: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	node.installations.unmark("v2", installationHoldsLoad)

	if err := awaitWithin(t, "the replacement", replaced); err != nil {
		t.Fatal(err)
	}
	if err := awaitWithin(t, "the shutdown", closed); err != nil {
		t.Fatal(err)
	}
	node.expectSelected(backendIDKoboldCPP, newBackend)
	node.expectRunning(backendIDKoboldCPP, newBackend)
	if err := node.service.ReplaceBackend(t.Context(), backendIDKoboldCPP, node.switchTo(backendIDKoboldCPP, newBackend)); !errors.Is(err, ErrRouterDraining) {
		t.Fatalf("a replacement during shutdown returned %v", err)
	}
}

func TestFamilySwitchDuringAReplacementDoesNotDeadlock(t *testing.T) {
	node := newReplacementNode(t, BackendModeKobold, time.Minute, map[string]string{"kobold-chat": koboldChatConfig, "llama-chat": llamaChatOneConfig})
	oldBackend := node.installations.install("kobold-v1", installationHoldsWork)
	newBackend := node.installations.install("kobold-v2")
	llamaBackend := node.installations.install("llama-v1")
	node.use(backendIDKoboldCPP, oldBackend)
	node.use(backendIDLlamaServer, llamaBackend)
	running := node.postAsync(chatRequestPath, "kobold-chat")
	node.installations.awaitAnswering("kobold-v1")
	replaced := node.replaceAsync(t.Context(), backendIDKoboldCPP, newBackend)
	node.awaitWaiters(backendIDKoboldCPP, 1)
	otherFamily := node.postAsync(chatRequestPath, "llama-chat")
	node.awaitWaiters(backendIDKoboldCPP, 2)

	node.installations.unmark("kobold-v1", installationHoldsWork)

	expectServedBy(t, running, oldBackend)
	if err := awaitWithin(t, "the replacement", replaced); err != nil {
		t.Fatal(err)
	}
	expectServedBy(t, otherFamily, llamaBackend)
	node.expectRunning(backendIDKoboldCPP)
	expectServedBy(t, node.postAsync(chatRequestPath, "kobold-chat"), newBackend)
}

func TestReplacementsAndFamilySwitchesInAnyOrderKeepServing(t *testing.T) {
	node := newReplacementNode(t, BackendModeKobold, time.Minute, map[string]string{"kobold-chat": koboldChatConfig, "llama-chat": llamaChatOneConfig})
	koboldBackends := []backendlaunch.Installation{node.installations.install("kobold-v1"), node.installations.install("kobold-v2")}
	llamaBackends := []backendlaunch.Installation{node.installations.install("llama-v1"), node.installations.install("llama-v2")}
	node.use(backendIDKoboldCPP, koboldBackends[0])
	node.use(backendIDLlamaServer, llamaBackends[0])
	var work sync.WaitGroup
	for _, model := range []string{"kobold-chat", "llama-chat"} {
		for range 2 {
			work.Go(func() {
				for range 2 {
					if recorder := node.post(chatRequestPath, model); recorder.Code != http.StatusOK {
						t.Errorf("%s: status=%d body=%s", model, recorder.Code, recorder.Body.String())
					}
				}
			})
		}
	}
	for backendID, installations := range map[string][]backendlaunch.Installation{backendIDKoboldCPP: koboldBackends, backendIDLlamaServer: llamaBackends} {
		work.Go(func() {
			for round := range 3 {
				if err := node.service.ReplaceBackend(t.Context(), backendID, node.switchTo(backendID, installations[(round+1)%2])); err != nil {
					t.Errorf("%s round %d: %v", backendID, round, err)
				}
			}
		})
	}
	finished := make(chan struct{})
	go func() {
		work.Wait()
		close(finished)
	}()
	awaitWithin(t, "requests and replacements to finish", finished)
}

func TestNodeStateListsABackendByItsSelectedInstallation(t *testing.T) {
	node := newReplacementNode(t, BackendModeKobold, time.Minute, nil)
	if listed := listedBackendIDs(node.service); slices.Contains(listed, backendIDKoboldCPP) {
		t.Fatalf("backends %v list KoboldCpp although none is installed", listed)
	}
	node.use(backendIDKoboldCPP, node.installations.install("v1"))
	if listed := listedBackendIDs(node.service); !slices.Contains(listed, backendIDKoboldCPP) {
		t.Fatalf("backends %v lack the installed KoboldCpp", listed)
	}
}

func listedBackendIDs(service *Service) []string {
	var listed []string
	for _, backend := range service.localNodeState(context.Background()).Backends {
		listed = append(listed, backend.ID)
	}
	return listed
}
