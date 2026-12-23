package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/analytics"
	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
	"tensors-router/internal/offloaddecisions"
	"tensors-router/internal/routinggroups"
	"tensors-router/internal/schedulingcost"
)

const (
	siblingOwnerNodeID  = "master"
	siblingOwnerModelID = "owner-think"
	linkedSibling       = "helper-think"
	loadedSibling       = "helper-fast"
	otherKwargsKeys     = "helper-other-keys"
	otherContextSize    = "helper-other-context"
)

func siblingHelperConfigs() map[string]string {
	return map[string]string{
		linkedSibling:    `{"backend_mode":"llama_sdcpp","model_param":"chat.gguf","contextsize":8192,"jinja_kwargs":{"enable_thinking":true}}`,
		loadedSibling:    `{"backend_mode":"llama_sdcpp","model_param":"chat.gguf","contextsize":8192,"jinja_kwargs":{"enable_thinking":false}}`,
		otherKwargsKeys:  `{"backend_mode":"llama_sdcpp","model_param":"chat.gguf","contextsize":8192,"jinja_kwargs":{"enable_thinking":false,"mode":"brief"}}`,
		otherContextSize: `{"backend_mode":"llama_sdcpp","model_param":"chat.gguf","contextsize":4096,"jinja_kwargs":{"enable_thinking":false}}`,
	}
}

func newSiblingHelperNode(t *testing.T, loadedModelID string, options ...registryBackedServiceOption) registryBackedDecisionNode {
	t.Helper()
	node := newRegistryBackedDecisionService(t, siblingHelperConfigs(), options...)
	if loadedModelID != "" {
		if err := node.service.loadLocalModel(context.Background(), loadedModelID, loadedModelID); err != nil {
			t.Fatal(err)
		}
	}
	return node
}

func statusAsReadByTheMaster(t *testing.T, service *Service) NodeRuntimeStatus {
	t.Helper()
	encoded, err := json.Marshal(service.localRuntimeStatus())
	if err != nil {
		t.Fatal(err)
	}
	var status NodeRuntimeStatus
	if err := json.Unmarshal(encoded, &status); err != nil {
		t.Fatal(err)
	}
	return status
}

func TestRuntimeStatusReportsTheSiblingsItsRuntimeCanServe(t *testing.T) {
	status := newSiblingHelperNode(t, loadedSibling).service.localRuntimeStatus()

	if status.ActiveTextConfig != loadedSibling+".kcpps" {
		t.Fatalf("active text config = %q, want the loaded sibling", status.ActiveTextConfig)
	}
	if want := []string{linkedSibling + ".kcpps"}; !slices.Equal(status.SharedTextConfigs, want) {
		t.Fatalf("shared text configs = %v, want %v: other kwargs keys or another context size need a reload", status.SharedTextConfigs, want)
	}
	if len(status.SharedImageConfigs) != 0 {
		t.Fatalf("shared image configs = %v, want none while the image runtime is empty", status.SharedImageConfigs)
	}
}

func TestRuntimeStatusReportsNoSiblingsWhenNothingIsLoaded(t *testing.T) {
	status := newSiblingHelperNode(t, "").service.localRuntimeStatus()

	if len(status.SharedTextConfigs) != 0 || len(status.SharedImageConfigs) != 0 {
		t.Fatalf("shared configs text=%v image=%v, want none for empty runtimes", status.SharedTextConfigs, status.SharedImageConfigs)
	}
}

func TestRuntimeStatusReportsSiblingsOfTheImageRuntime(t *testing.T) {
	node := newRegistryBackedDecisionService(t, map[string]string{
		"paint-think": `{"backend_mode":"llama_sdcpp","sdmodel":"paint.safetensors","jinja_kwargs":{"enable_thinking":true}}`,
		"paint-fast":  `{"backend_mode":"llama_sdcpp","sdmodel":"paint.safetensors","jinja_kwargs":{"enable_thinking":false}}`,
	})
	if err := node.service.loadLocalModel(context.Background(), "paint-fast", "paint-fast"); err != nil {
		t.Fatal(err)
	}

	status := node.service.localRuntimeStatus()

	if want := []string{"paint-think.kcpps"}; !slices.Equal(status.SharedImageConfigs, want) || len(status.SharedTextConfigs) != 0 {
		t.Fatalf("shared configs image=%v text=%v, want only the image runtime to report %v", status.SharedImageConfigs, status.SharedTextConfigs, want)
	}
}

func TestSiblingThatRunsInItsOwnProcessIsNotReportedAsShared(t *testing.T) {
	node := newSiblingHelperNode(t, loadedSibling, withSeparatePool(), withModelState(newSeparateRuntimeOverrideStore(t, linkedSibling)))

	if shared := node.service.localRuntimeStatus().SharedTextConfigs; len(shared) != 0 {
		t.Fatalf("shared text configs = %v, want none: serving the separate sibling starts another process", shared)
	}
}

func siblingJobCost(modelID string) schedulingcost.ModelCost {
	return schedulingcost.ModelCost{ModelID: modelID, Section: analytics.SectionLLM, SlopesMS: []float64{0, 80}, Samples: 100}
}

func siblingLoadCosts(modelIDs ...string) []schedulingcost.LoadCost {
	var loads []schedulingcost.LoadCost
	for _, modelID := range modelIDs {
		loads = append(loads, schedulingcost.LoadCost{ConfigFilename: modelID + ".kcpps", LoadMS: 10000})
	}
	return loads
}

func planLendingToLinkedSibling(helperModels []cluster.Model, helperStatus NodeRuntimeStatus, mayLoad bool, helperLoads []schedulingcost.LoadCost) offloadPlan {
	job := schedulingcost.TextWork(0, 100)
	owner := testClusterModel(siblingOwnerModelID, siblingOwnerNodeID, "weights", "config", cluster.SourceLocal)
	owner.Capabilities.Context = 8192
	index := newRoutingLinkIndex(routingLinkSnapshot{Text: []routinggroups.Link{{
		Owner:          routinggroups.Endpoint{NodeID: siblingOwnerNodeID, ModelID: siblingOwnerModelID},
		Helper:         routinggroups.Endpoint{NodeID: registryBackedNodeID, ModelID: linkedSibling},
		LoadIfUnloaded: mayLoad,
	}}})
	statuses := map[string]NodeRuntimeStatus{
		siblingOwnerNodeID: {ActiveTextConfig: owner.Filename, TextQueue: []offloadModelStats{{
			ModelID: siblingOwnerModelID, PendingCount: 3, PendingWork: job.Scaled(3), PendingLargestContext: 1000, BacklogCount: 4, BacklogWork: job.Scaled(4),
		}}},
		registryBackedNodeID: helperStatus,
	}
	costs := schedulingcost.Merge(map[string]schedulingcost.NodeCosts{
		siblingOwnerNodeID:   {Models: []schedulingcost.ModelCost{siblingJobCost(siblingOwnerModelID)}},
		registryBackedNodeID: {Models: []schedulingcost.ModelCost{siblingJobCost(linkedSibling)}, Loads: helperLoads},
	})
	owners := lendingOwnersForLane(cluster.RouteLaneText, append([]cluster.Model{owner}, helperModels...), index, statuses)
	return planOffloadLeases(cluster.RouteLaneText, owners, costs, time.Now(), testPlanPolicy)
}

type siblingLendingCase struct {
	name           string
	mayLoad        bool
	pricedLoads    []string
	unloadedReason string
}

func siblingLendingCases(heldModelID string) []siblingLendingCase {
	return []siblingLendingCase{
		{"helper just finished its own request", true, []string{linkedSibling, heldModelID}, reasonHelperRecentlyBusy},
		{"link forbids loading", false, []string{linkedSibling, heldModelID}, reasonLoadForbidden},
		{"linked config was never loaded", true, []string{heldModelID}, reasonSwitchUnpriced},
	}
}

func TestWorkIsLentToTheSiblingOfALoadedConfigForFree(t *testing.T) {
	node := newSiblingHelperNode(t, loadedSibling)
	status := statusAsReadByTheMaster(t, node.service)

	for _, test := range siblingLendingCases(loadedSibling) {
		t.Run(test.name, func(t *testing.T) {
			plan := planLendingToLinkedSibling(node.registry.Models(), status, test.mayLoad, siblingLoadCosts(test.pricedLoads...))

			decision := decisionFor(t, plan, registryBackedNodeID)
			if decision.Outcome != offloaddecisions.OutcomeGranted || len(plan.leases) != 1 || plan.leases[0].Probe {
				t.Fatalf("outcome=%s reason=%q leases=%+v, want one priced lease", decision.Outcome, decision.Reason, plan.leases)
			}
			if decision.SwitchMS != 0 {
				t.Fatalf("switch_ms = %v, want 0 for a config the runtime already serves", decision.SwitchMS)
			}
		})
	}
}

func requireUnloadedHelperReasons(t *testing.T, heldModelID string, models []cluster.Model, status NodeRuntimeStatus) {
	t.Helper()
	for _, test := range siblingLendingCases(heldModelID) {
		t.Run(test.name, func(t *testing.T) {
			plan := planLendingToLinkedSibling(models, status, test.mayLoad, siblingLoadCosts(test.pricedLoads...))

			decision := decisionFor(t, plan, registryBackedNodeID)
			if len(plan.leases) != 0 || decision.Outcome != offloaddecisions.OutcomeSkipped || decision.Reason != test.unloadedReason {
				t.Fatalf("outcome=%s reason=%q leases=%+v, want a skip for %s", decision.Outcome, decision.Reason, plan.leases, test.unloadedReason)
			}
		})
	}
}

func TestLinkedConfigStaysUnloadedWhileTheHelperHoldsANonSibling(t *testing.T) {
	node := newSiblingHelperNode(t, otherKwargsKeys)

	requireUnloadedHelperReasons(t, otherKwargsKeys, node.registry.Models(), statusAsReadByTheMaster(t, node.service))
}

func TestHelperThatDoesNotReportSharedConfigsIsMatchedByFilename(t *testing.T) {
	node := newSiblingHelperNode(t, loadedSibling)
	status := statusAsReadByTheMaster(t, node.service)
	status.SharedTextConfigs = nil

	requireUnloadedHelperReasons(t, loadedSibling, node.registry.Models(), status)
}

func helperCandidateLoaded(t *testing.T, lane string, filename string, status NodeRuntimeStatus) bool {
	t.Helper()
	endpoint := routinggroups.Endpoint{NodeID: "helper", ModelID: "linked"}
	models := map[routinggroups.Endpoint]cluster.Model{endpoint: {NodeID: "helper", Filename: filename}}
	candidate, known := offloadCandidateFor(lane, endpoint, models, map[string]NodeRuntimeStatus{"helper": status})
	if !known {
		t.Fatal("the linked helper was not found")
	}
	return candidate.Loaded
}

func TestSharedConfigsCountAsLoadedOnlyInTheirOwnLane(t *testing.T) {
	status := NodeRuntimeStatus{ActiveTextConfig: "Text.kcpps", SharedTextConfigs: []string{"TextSibling.kcpps"}, ActiveImageConfig: "Image.kcpps", SharedImageConfigs: []string{"ImageSibling.kcpps"}}

	for _, test := range []struct {
		lane     string
		filename string
		loaded   bool
	}{
		{cluster.RouteLaneText, "TextSibling.kcpps", true},
		{cluster.RouteLaneText, "ImageSibling.kcpps", false},
		{cluster.RouteLaneImage, "ImageSibling.kcpps", true},
		{cluster.RouteLaneImage, "TextSibling.kcpps", false},
	} {
		if loaded := helperCandidateLoaded(t, test.lane, test.filename, status); loaded != test.loaded {
			t.Errorf("%s in the %s lane: loaded=%t, want %t", test.filename, test.lane, loaded, test.loaded)
		}
	}
}

func TestPlannerKeepsConfigNamesThatDifferOnlyInCaseApart(t *testing.T) {
	status := NodeRuntimeStatus{ActiveTextConfig: "Chat.kcpps", SharedTextConfigs: []string{"Think.kcpps"}}

	for filename, loaded := range map[string]bool{"Chat.kcpps": true, "chat.kcpps": false, "Think.kcpps": true, "think.kcpps": false, "Think.KCPPS": false} {
		if got := helperCandidateLoaded(t, cluster.RouteLaneText, filename, status); got != loaded {
			t.Errorf("%s: loaded=%t, want %t", filename, got, loaded)
		}
	}
}

func TestSiblingsKeepConfigNamesThatDifferOnlyInCaseApart(t *testing.T) {
	profile := func(content string) catalog.ChatTemplateProfile {
		return catalog.ChatTemplateProfileForConfig([]byte(content), catalog.RequestProfilePolicy{})
	}
	held := profile(`{"model_param":"chat.gguf","jinja_kwargs":{"enable_thinking":true}}`)
	state := newActiveConfigState()
	state.filename = "Chat.kcpps"
	applyPhysicalLoadProfileLocked(state, "Chat.kcpps", held, readinessText)
	models := []catalog.Model{
		{Filename: "CHAT.kcpps", ChatTemplate: profile(`{"model_param":"unrelated.gguf","jinja_kwargs":{"enable_thinking":true}}`)},
		{Filename: "Chat.kcpps", ChatTemplate: held},
		{Filename: "chat.kcpps", ChatTemplate: profile(`{"model_param":"chat.gguf","jinja_kwargs":{"enable_thinking":false}}`)},
	}

	if got, want := siblingConfigsServedBy(state, models), []string{"chat.kcpps"}; !slices.Equal(got, want) {
		t.Fatalf("siblings of Chat.kcpps = %v, want %v", got, want)
	}
}

func postBorrowedChatWithoutLoadPermission(service *Service, modelID string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"`+modelID+`","messages":[]}`))
	request.Header.Set("Content-Type", "application/json")
	service.ServeHTTP(recorder, markBorrowedRequest(request))
	return recorder
}

func TestBorrowedWorkForASiblingNeedsNoLoadPermission(t *testing.T) {
	node := newSiblingHelperNode(t, loadedSibling)

	recorder := postBorrowedChatWithoutLoadPermission(node.service, linkedSibling)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d body %s, want the loaded sibling to serve it", recorder.Code, recorder.Body.String())
	}
	if reloads := node.text.reloads.Load(); reloads != 1 {
		t.Fatalf("backend loaded %d times, want only the initial load", reloads)
	}
}

func requireBorrowedWorkReturned(t *testing.T, node registryBackedDecisionNode, modelID string) {
	t.Helper()
	recorder := postBorrowedChatWithoutLoadPermission(node.service, modelID)
	if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), offloadReturnedCode) {
		t.Fatalf("status %d body %s, want 409 offload_returned", recorder.Code, recorder.Body.String())
	}
	if active := node.service.activeTextConfigFilename(); active != loadedSibling+".kcpps" || node.text.reloads.Load() != 1 {
		t.Fatalf("active=%q loads=%d, want the helper to keep its own model", active, node.text.reloads.Load())
	}
}

func TestBorrowedWorkForANonSiblingStillNeedsLoadPermission(t *testing.T) {
	requireBorrowedWorkReturned(t, newSiblingHelperNode(t, loadedSibling), otherKwargsKeys)
}

func TestBorrowedWorkForASeparateSiblingStillNeedsLoadPermission(t *testing.T) {
	node := newSiblingHelperNode(t, loadedSibling, withSeparatePool(), withModelState(newSeparateRuntimeOverrideStore(t, linkedSibling)))

	requireBorrowedWorkReturned(t, node, linkedSibling)
	if started := node.separate.reloads.Load(); started != 0 {
		t.Fatalf("the separate process loaded %d times without permission", started)
	}
}
