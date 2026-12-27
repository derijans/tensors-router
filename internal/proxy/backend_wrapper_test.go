package proxy

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendlaunch"
)

func buildFakeWrapper(t *testing.T) string {
	t.Helper()
	wrapper := filepath.Join(t.TempDir(), "wrapper.exe")
	if output, err := exec.Command("go", "build", "-o", wrapper, "./testdata/fakewrapper").CombinedOutput(); err != nil {
		t.Fatalf("build the fake wrapper: %v: %s", err, output)
	}
	return wrapper
}

func wrappedPrograms(t *testing.T, wrapper string) []string {
	t.Helper()
	content, err := os.ReadFile(wrapper + ".log")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

type wrapperChange struct {
	node     *replacementNode
	next     string
	previous string
	reverted bool
}

func (change *wrapperChange) Apply() {
	change.previous = change.node.wrapperPath()
	change.node.wrapper.Store(&change.next)
}

func (change *wrapperChange) Commit(context.Context) error { return nil }

func (change *wrapperChange) Revert(context.Context) error {
	change.reverted = true
	change.node.wrapper.Store(&change.previous)
	return nil
}

func TestSharedAndSeparateRuntimesStartThroughTheWrapper(t *testing.T) {
	for name, family := range map[string]struct {
		mode      string
		backendID string
		config    string
	}{
		"koboldcpp": {BackendModeKobold, backendIDKoboldCPP, koboldChatConfig},
		"llama":     {BackendModeLlamaSDCPP, backendIDLlamaServer, llamaChatOneConfig},
	} {
		t.Run(name, func(t *testing.T) {
			node := newReplacementNode(t, family.mode, time.Minute, map[string]string{"main": family.config, "side": family.config}, withSeparateOverrides(t, "side"))
			first, second := node.installations.install("v1"), node.installations.install("v2")
			wrapper := buildFakeWrapper(t)
			node.wrapper.Store(&wrapper)
			node.use(family.backendID, first)
			expectServedBy(t, node.postAsync(chatRequestPath, "main"), first)
			expectServedBy(t, node.postAsync(chatRequestPath, "side"), first)
			for _, program := range wrappedPrograms(t, wrapper) {
				if program != first.BinaryPath {
					t.Fatalf("the wrapper got %q, want %q", program, first.BinaryPath)
				}
			}
			if started := len(wrappedPrograms(t, wrapper)); started < 2 {
				t.Fatalf("the wrapper started %d backends", started)
			}

			if err := node.service.ReplaceBackend(t.Context(), family.backendID, node.switchTo(family.backendID, second)); err != nil {
				t.Fatal(err)
			}
			expectServedBy(t, node.postAsync(chatRequestPath, "main"), second)
			if programs := wrappedPrograms(t, wrapper); programs[len(programs)-1] != second.BinaryPath {
				t.Fatalf("after the switch the wrapper got %q", programs[len(programs)-1])
			}
		})
	}
}

func TestAMissingWrapperIsRolledBackAndNamed(t *testing.T) {
	node := newReplacementNode(t, BackendModeKobold, time.Minute, map[string]string{"main": koboldChatConfig})
	installation := node.installations.install("v1")
	node.use(backendIDKoboldCPP, installation)
	expectServedBy(t, node.postAsync(chatRequestPath, "main"), installation)

	change := &wrapperChange{node: node, next: filepath.Join(t.TempDir(), "missing.exe")}
	err := node.service.ReplaceBackend(t.Context(), backendIDKoboldCPP, change)
	if err == nil || !strings.Contains(err.Error(), change.next) || !change.reverted {
		t.Fatalf("got %v, reverted %t", err, change.reverted)
	}
	expectServedBy(t, node.postAsync(chatRequestPath, "main"), installation)
}

func TestAWrapperThatDisappearedIsNamedAtTheNextStart(t *testing.T) {
	node := newReplacementNode(t, BackendModeLlamaSDCPP, time.Minute, map[string]string{"main": llamaChatOneConfig})
	node.use(backendIDLlamaServer, backendlaunch.Installation(node.installations.install("v1")))
	missing := filepath.Join(t.TempDir(), "missing.exe")
	node.wrapper.Store(&missing)
	response := node.post(chatRequestPath, "main")
	if response.Code == http.StatusOK || !strings.Contains(response.Body.String(), "missing.exe") {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body)
	}
}

func TestAnIdleSeparateRuntimeTakesOverAChangedWrapper(t *testing.T) {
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
			installation := node.installations.install("v1")
			node.use(family.backendID, installation)
			expectServedBy(t, node.postAsync(chatRequestPath, "side"), installation)

			wrapper := buildFakeWrapper(t)
			if err := node.service.ReplaceBackend(t.Context(), family.backendID, &wrapperChange{node: node, next: wrapper}); err != nil {
				t.Fatal(err)
			}
			started := len(wrappedPrograms(t, wrapper))
			expectServedBy(t, node.postAsync(chatRequestPath, "side"), installation)
			if len(wrappedPrograms(t, wrapper)) == started {
				t.Fatal("the separate runtime still runs without the new wrapper")
			}
		})
	}
}
