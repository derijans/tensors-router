package proxy

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

const concurrentSwitchWindow = 300 * time.Millisecond

func selectorlessAnswerDuringSwitchIsValid(status int, body string) bool {
	return selectorlessAnswerNamesOneOf(status, body, "da", "db")
}

func selectorlessAnswerNamesOneOf(status int, body string, modelIDs ...string) bool {
	if status != http.StatusOK {
		return false
	}
	for _, modelID := range modelIDs {
		if strings.Contains(body, `"model":"`+modelID+`"`) {
			return true
		}
	}
	return false
}

func runSelectorlessDuringConcurrentSwitches(t *testing.T, configs map[string]string, answerIsValid func(status int, body string) bool) {
	t.Helper()
	node := newRegistryBackedDecisionService(t, configs)
	node.text.onReload = func(string) { time.Sleep(2 * time.Millisecond) }
	deadline := time.Now().Add(concurrentSwitchWindow)
	var workers sync.WaitGroup

	workers.Go(func() {
		for switchIndex := 0; time.Now().Before(deadline); switchIndex++ {
			modelID := []string{"da", "db"}[switchIndex%2]
			recorder := postDecisionRequest(node.service, pathSystemOne, `{"model":"`+modelID+`","questions":{}}`, nil)
			if recorder.Code != http.StatusOK {
				t.Errorf("named %s request status=%d body=%s", modelID, recorder.Code, recorder.Body.String())
			}
		}
	})
	for range 4 {
		workers.Go(func() {
			for time.Now().Before(deadline) {
				recorder := postDecisionRequest(node.service, pathSystemOne, `{"questions":{}}`, nil)
				if !answerIsValid(recorder.Code, recorder.Body.String()) {
					t.Errorf("selectorless request status=%d body=%s", recorder.Code, recorder.Body.String())
				}
			}
		})
	}
	workers.Wait()
}

func TestSelectorlessSelectionDuringConcurrentSwitches(t *testing.T) {
	runSelectorlessDuringConcurrentSwitches(t, twoSettledDecisionConfigs(), selectorlessAnswerDuringSwitchIsValid)
}

func TestSelectorlessSelectionDuringConcurrentSwitchesAlwaysPicksMarkedConfig(t *testing.T) {
	runSelectorlessDuringConcurrentSwitches(t, settledDecisionConfigsWithDBMarked(), func(status int, body string) bool {
		return selectorlessAnswerNamesOneOf(status, body, "db")
	})
}
