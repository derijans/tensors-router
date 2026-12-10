package proxy

import (
	"fmt"
	"log"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
)

type decisionModelChoice struct {
	publicID            string
	conflictingDefaults []string
}

func chooseSelectorlessDecisionModel(candidates map[string]selectionCandidate, path string) (decisionModelChoice, error) {
	if marked := candidateIDsByteOrdered(candidates, markedAsDecisionDefault); len(marked) > 0 {
		choice := decisionModelChoice{publicID: marked[0]}
		if len(marked) > 1 {
			choice.conflictingDefaults = marked
		}
		return choice, nil
	}
	for _, preferred := range []func(selectionCandidate) bool{holdsLoadedRuntime, anyCandidate} {
		if ids := candidateIDsByteOrdered(candidates, preferred); len(ids) > 0 {
			return decisionModelChoice{publicID: ids[0]}, nil
		}
	}
	return decisionModelChoice{}, transportRouteError{http.StatusServiceUnavailable, "backend_unavailable", fmt.Sprintf("%s has no compatible %s model", path, decisionSelectionFamily)}
}

func candidateIDsByteOrdered(candidates map[string]selectionCandidate, include func(selectionCandidate) bool) []string {
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if include(candidate) {
			ids = append(ids, candidate.publicID)
		}
	}
	sort.Strings(ids)
	return ids
}

func markedAsDecisionDefault(candidate selectionCandidate) bool { return candidate.decisionDefault }

func holdsLoadedRuntime(candidate selectionCandidate) bool { return candidate.loaded }

func anyCandidate(selectionCandidate) bool { return true }

type decisionDefaultConflictLog struct {
	mu       sync.Mutex
	reported []string
}

func (conflicts *decisionDefaultConflictLog) report(logger *log.Logger, choice decisionModelChoice) {
	conflicts.mu.Lock()
	defer conflicts.mu.Unlock()
	if slices.Equal(conflicts.reported, choice.conflictingDefaults) {
		return
	}
	conflicts.reported = choice.conflictingDefaults
	if len(choice.conflictingDefaults) > 0 && logger != nil {
		logger.Printf("decision default conflict: marked=%s chosen=%s", strings.Join(choice.conflictingDefaults, ", "), choice.publicID)
	}
}
