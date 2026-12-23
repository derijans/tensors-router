package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tensors-router/internal/cluster"
	"tensors-router/internal/offloaddecisions"
	"tensors-router/internal/offloadsettings"
	"tensors-router/internal/routinggroups"
)

func TestMasterWithoutAMasterURLLendsItsOwnWorkToASlave(t *testing.T) {
	releaseMaster := make(chan struct{})
	var slaveServed atomic.Int32
	master, _ := newTestServiceWithConfigContents(t, imageBackendHandler(func() { <-releaseMaster }), map[string]string{
		"krea": `{"nomodel":true,"sdmodel":"dream.safetensors"}`,
	})
	slave, _ := newTestServiceWithConfigContents(t, imageBackendHandler(func() { slaveServed.Add(1) }), map[string]string{
		"krea11": `{"nomodel":true,"sdmodel":"dream.safetensors"}`,
	})
	masterServer := httptest.NewServer(master)
	slaveServer := httptest.NewServer(slave)
	t.Cleanup(masterServer.Close)
	t.Cleanup(slaveServer.Close)
	joinCluster(t, master, "master", cluster.RoleMaster, "", "", slaveServer.URL)
	joinCluster(t, slave, "slave", cluster.RoleSlave, slaveServer.URL, masterServer.URL, masterServer.URL)

	ownerModel := testClusterImageModel("krea", "master", "weights", "config-master", cluster.SourceMaster, "dream")
	ownerModel.NodeURL = ""
	helperModel := testClusterImageModel("krea11", "slave", "weights", "config-slave", cluster.SourceLocal, "dream")
	helperModel.NodeURL = slaveServer.URL
	master.registry = registryWith(t, cluster.RoleMaster, "master", "", ownerModel)
	if err := master.registry.UpdateNode(cluster.Snapshot{NodeID: "slave", NodeURL: slaveServer.URL, Models: []cluster.Model{helperModel}, ProtocolVersion: cluster.ProtocolVersion}); err != nil {
		t.Fatal(err)
	}
	slave.registry = registryWith(t, cluster.RoleSlave, "slave", slaveServer.URL, helperModel)
	link := routingLinkSnapshot{Image: []routinggroups.Link{{
		Owner:          routinggroups.Endpoint{NodeID: "master", ModelID: ownerImageID},
		Helper:         routinggroups.Endpoint{NodeID: "slave", ModelID: helperImageID},
		LoadIfUnloaded: true,
	}}}
	master.installRoutingLinks(link)
	slave.installRoutingLinks(link)
	tuneScheduler(master.scheduler, func(settings *offloadsettings.Settings) { settings.ProbeIdle = time.Nanosecond })
	decisions := &recordedDecisions{}
	master.scheduler.decisions = decisions

	const requests = 4
	codes := make(chan int, requests)
	for range requests {
		go func() { codes <- postOwnerImage(t, masterServer.URL) }()
	}
	deadline := time.Now().Add(5 * time.Second)
	for slaveServed.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	servedWhileMasterWasBusy := slaveServed.Load()
	close(releaseMaster)
	for range requests {
		if code := <-codes; code != http.StatusOK {
			t.Fatalf("owner request status %d, want 200 whether served locally or lent", code)
		}
	}

	if servedWhileMasterWasBusy == 0 {
		t.Fatalf("the slave served nothing; returned = %+v", decisions.withOutcome(offloaddecisions.OutcomeReturned))
	}
}

func masterLendingTo(t *testing.T, helper http.HandlerFunc) (*Service, *recordedDecisions) {
	t.Helper()
	helperServer := httptest.NewServer(helper)
	t.Cleanup(helperServer.Close)
	master, _ := newTestService(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	joinCluster(t, master, "master", cluster.RoleMaster, "", "", helperServer.URL)
	master.registry = cluster.NewRegistry(cluster.RoleMaster, "master", "")
	if err := master.registry.UpdateNode(cluster.Snapshot{NodeID: "helper", NodeURL: helperServer.URL, ProtocolVersion: cluster.ProtocolVersion}); err != nil {
		t.Fatal(err)
	}
	decisions := &recordedDecisions{}
	master.scheduler.decisions = decisions
	return master, decisions
}

func issueLeaseToHelper(master *Service) {
	master.scheduler.leaseBook.Replace([]offloadLease{{
		Lane:          cluster.RouteLaneText,
		OwnerNodeID:   "master",
		OwnerModelID:  "owner-model",
		HelperNodeID:  "helper",
		HelperModelID: "helper-model",
		ExpiresAt:     time.Now().Add(time.Minute),
	}})
}

func lendOwnChat(master *Service) (*http.Response, error) {
	body := `{"model":"owner-model","stream":true,"messages":[]}`
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer client-key")
	return master.sendOffloadedRequest(context.Background(), cluster.RouteLaneText, "owner-model", request, []byte(body))
}

func TestMasterStreamsTheHelpersAnswerToItsOwnLentRequest(t *testing.T) {
	finishAnswer := make(chan struct{})
	received := make(chan *http.Request, 1)
	receivedBody := make(chan string, 1)
	master, _ := masterLendingTo(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- r
		receivedBody <- string(body)
		_, _ = w.Write([]byte("first "))
		w.(http.Flusher).Flush()
		<-finishAnswer
		_, _ = w.Write([]byte("last"))
	})
	issueLeaseToHelper(master)

	response, err := lendOwnChat(master)
	close(finishAnswer)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	if err != nil || string(answer) != "first last" {
		t.Fatalf("answer %q error %v, want the whole stream", answer, err)
	}

	request := <-received
	if request.URL.Path != nodeInferencePrefix+"/v1/chat/completions" || request.Header.Get(offloadMarkerHeader) != "1" {
		t.Fatalf("helper received path=%q marker=%q, want borrowed node inference", request.URL.Path, request.Header.Get(offloadMarkerHeader))
	}
	if authorization := request.Header.Get("Authorization"); authorization != "Bearer secret" {
		t.Fatalf("helper received authorization %q, want only the cluster token", authorization)
	}
	if body := <-receivedBody; !strings.Contains(body, `"helper-model"`) {
		t.Fatalf("helper received body %s, want its own model id", body)
	}
}

func TestMasterTakesItsOwnRequestBackWhenTheHelperRefusesIt(t *testing.T) {
	master, _ := masterLendingTo(t, func(w http.ResponseWriter, _ *http.Request) { writeOffloadReturned(w) })
	issueLeaseToHelper(master)

	if response, err := lendOwnChat(master); !errors.Is(err, errOffloadReturned) {
		t.Fatalf("response %v error %v, want the request returned to its owner", response, err)
	}
}

func TestMasterRecordsWhyItCouldNotRelayItsOwnRequest(t *testing.T) {
	master, decisions := masterLendingTo(t, func(http.ResponseWriter, *http.Request) {
		t.Error("the helper was reached without a live lease")
	})

	if response, err := lendOwnChat(master); err == nil {
		t.Fatalf("response %v, want a refusal without a live lease", response)
	}
	refused := decisions.withOutcome(offloaddecisions.OutcomeRelayRefused)
	if len(refused) != 1 || refused[0].Reason != relayRefusedNoLiveLease || refused[0].OwnerNodeID != "master" {
		t.Fatalf("relay refusals = %+v, want one %s for the master's own request", refused, relayRefusedNoLiveLease)
	}
}
