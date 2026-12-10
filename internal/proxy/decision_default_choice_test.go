package proxy

import (
	"bytes"
	"errors"
	"log"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type decisionCandidateState int

const (
	idleCandidate decisionCandidateState = iota
	loadedCandidate
	markedCandidate
)

func decisionCandidates(states map[string]decisionCandidateState) map[string]selectionCandidate {
	candidates := make(map[string]selectionCandidate, len(states))
	for publicID, state := range states {
		candidates[publicID] = selectionCandidate{publicID: publicID, loaded: state == loadedCandidate, decisionDefault: state == markedCandidate}
	}
	return candidates
}

func chooseDecisionModelExpecting(t *testing.T, states map[string]decisionCandidateState, want string) decisionModelChoice {
	t.Helper()
	choice, err := chooseSelectorlessDecisionModel(decisionCandidates(states), pathSystemOne)
	if err != nil || choice.publicID != want {
		t.Fatalf("chose %q err=%v, want %q", choice.publicID, err, want)
	}
	return choice
}

func TestDecisionChoiceByteOrderIsCaseSensitive(t *testing.T) {
	chooseDecisionModelExpecting(t, map[string]decisionCandidateState{"d1-a": idleCandidate, "D1-b": idleCandidate}, "D1-b")
}

func TestDecisionChoiceSeveralLoadedPicksFirstLoaded(t *testing.T) {
	chooseDecisionModelExpecting(t, map[string]decisionCandidateState{"a": idleCandidate, "b": loadedCandidate, "c": loadedCandidate}, "b")
}

func TestDecisionChoiceMarkedBeatsLoaded(t *testing.T) {
	choice := chooseDecisionModelExpecting(t, map[string]decisionCandidateState{"a": loadedCandidate, "b": markedCandidate}, "b")

	if len(choice.conflictingDefaults) != 0 {
		t.Fatalf("one marked config reported a conflict: %q", choice.conflictingDefaults)
	}
}

func TestDecisionChoiceSeveralMarkedPicksFirstAndReportsOnce(t *testing.T) {
	choice := chooseDecisionModelExpecting(t, map[string]decisionCandidateState{"zeta": markedCandidate, "alpha": markedCandidate, "beta": loadedCandidate}, "alpha")
	if want := []string{"alpha", "zeta"}; !reflect.DeepEqual(choice.conflictingDefaults, want) {
		t.Fatalf("conflictingDefaults=%q, want %q", choice.conflictingDefaults, want)
	}
	var output bytes.Buffer
	logger := log.New(&output, "", 0)
	var conflicts decisionDefaultConflictLog

	for range 3 {
		conflicts.report(logger, choice)
	}

	if got, want := output.String(), "decision default conflict: marked=alpha, zeta chosen=alpha\n"; got != want {
		t.Fatalf("log after three reports of one marked set = %q, want %q", got, want)
	}
	widened := chooseDecisionModelExpecting(t, map[string]decisionCandidateState{"zeta": markedCandidate, "alpha": markedCandidate, "beta": markedCandidate}, "alpha")
	conflicts.report(logger, widened)
	if lines := strings.Count(output.String(), "\n"); lines != 2 {
		t.Fatalf("log after a new marked set has %d lines, want 2: %q", lines, output.String())
	}
}

func TestDecisionChoiceWithoutConflictLogsNothing(t *testing.T) {
	var output bytes.Buffer
	var conflicts decisionDefaultConflictLog

	conflicts.report(log.New(&output, "", 0), decisionModelChoice{publicID: "alpha"})

	if output.Len() != 0 {
		t.Fatalf("a choice without conflicting defaults logged %q", output.String())
	}
}

func TestDecisionChoiceWithoutCandidatesIsUnavailable(t *testing.T) {
	_, err := chooseSelectorlessDecisionModel(map[string]selectionCandidate{}, pathSystemOne)

	var routeErr transportRouteError
	if !errors.As(err, &routeErr) || routeErr.status != http.StatusServiceUnavailable || routeErr.code != "backend_unavailable" {
		t.Fatalf("err=%v, want 503 backend_unavailable", err)
	}
}
