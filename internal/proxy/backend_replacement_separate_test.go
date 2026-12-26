package proxy

import (
	"testing"
	"time"
)

func TestBusySeparateRuntimeMovesToTheNewBackendOnceIdle(t *testing.T) {
	for name, family := range map[string]struct {
		mode      string
		backendID string
		config    string
	}{
		"koboldcpp": {BackendModeKobold, backendIDKoboldCPP, koboldChatConfig},
		"llama":     {BackendModeLlamaSDCPP, backendIDLlamaServer, llamaChatOneConfig},
	} {
		t.Run(name, func(t *testing.T) {
			node := newReplacementNode(t, family.mode, time.Minute, map[string]string{"side": family.config}, withSeparateOverrides(t, "side"))
			oldBackend := node.installations.install("v1", installationHoldsWork)
			newBackend := node.installations.install("v2")
			node.use(family.backendID, oldBackend)
			running := node.postAsync(chatRequestPath, "side")
			node.installations.awaitAnswering("v1")

			replaced := node.replaceAsync(t.Context(), family.backendID, newBackend)
			if err := awaitWithin(t, "the replacement beside a busy separate runtime", replaced); err != nil {
				t.Fatal(err)
			}
			node.expectRunning(family.backendID, oldBackend)
			node.installations.unmark("v1", installationHoldsWork)

			expectServedBy(t, running, oldBackend)
			awaitCondition(t, "the separate runtime left the old backend", func() bool {
				for _, installation := range node.service.RunningBackendInstallations(family.backendID) {
					if installation == oldBackend {
						return false
					}
				}
				return true
			})
			expectServedBy(t, node.postAsync(chatRequestPath, "side"), newBackend)
			node.expectRunning(family.backendID, newBackend)
		})
	}
}

func TestSeparateRuntimeStillStartingOnTheOldBackendMovesToo(t *testing.T) {
	node := newReplacementNode(t, BackendModeLlamaSDCPP, time.Minute, map[string]string{"side": llamaChatOneConfig}, withSeparateOverrides(t, "side"))
	oldBackend := node.installations.install("v1", installationHoldsLoad)
	newBackend := node.installations.install("v2")
	node.use(backendIDLlamaServer, oldBackend)
	first := node.postAsync(chatRequestPath, "side")
	awaitCondition(t, "the separate runtime is starting", func() bool { return len(node.installations.launches()) == 1 })

	if err := node.service.ReplaceBackend(t.Context(), backendIDLlamaServer, node.switchTo(backendIDLlamaServer, newBackend)); err != nil {
		t.Fatal(err)
	}
	node.installations.unmark("v1", installationHoldsLoad)

	expectServedBy(t, first, oldBackend)
	awaitCondition(t, "the separate runtime left the old backend", func() bool {
		return len(node.service.RunningBackendInstallations(backendIDLlamaServer)) == 0
	})
	expectServedBy(t, node.postAsync(chatRequestPath, "side"), newBackend)
}

func TestFailedReplacementLeavesSeparateRuntimesAlone(t *testing.T) {
	node := newReplacementNode(t, BackendModeKobold, time.Minute, map[string]string{"side": koboldChatConfig}, withSeparateOverrides(t, "side"))
	oldBackend := node.installations.install("v1")
	node.use(backendIDKoboldCPP, oldBackend)
	release, err := node.service.leaseBackendFamily(t.Context(), BackendModeKobold)
	if err != nil {
		t.Fatal(err)
	}
	release()
	expectServedBy(t, node.postAsync(chatRequestPath, "side"), oldBackend)
	node.extraArgs.Store(&[]string{"--broken-setting"})

	replaceErr := node.service.ReplaceBackend(t.Context(), backendIDKoboldCPP, node.switchTo(backendIDKoboldCPP, node.installations.install("v2")))
	if replaceErr == nil {
		t.Fatal("a backend that cannot start with its settings was accepted")
	}
	node.service.backendReplacer.active.Wait()

	node.expectRunning(backendIDKoboldCPP, oldBackend)
	expectServedBy(t, node.postAsync(chatRequestPath, "side"), oldBackend)
}
