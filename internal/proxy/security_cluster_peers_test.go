package proxy

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestRegisteredClusterPeerReadsDialHostObservedIPAndMasterHost(t *testing.T) {
	peer := registeredClusterPeer(" worker ", "https://worker.lan:8443", "10.0.0.7:51234", "master.lan:8443")
	want := securityClusterPeer{NodeID: "worker", DialHost: "worker.lan", ObservedIP: "10.0.0.7", MasterHost: "master.lan"}
	if peer != want {
		t.Fatalf("registered peer %#v, want %#v", peer, want)
	}
}

func TestSecurityClusterPeersKeepLatestRecordAndListSortedCopies(t *testing.T) {
	peers := newSecurityClusterPeers()
	peers.record(securityClusterPeer{NodeID: "zeta", ObservedIP: "10.0.0.9", MasterHost: "master.lan"})
	peers.record(securityClusterPeer{NodeID: "alpha", ObservedIP: "10.0.0.1", MasterHost: "master.lan"})
	peers.record(securityClusterPeer{NodeID: "alpha", ObservedIP: "10.0.0.2", MasterHost: "10.0.0.100"})
	peers.record(securityClusterPeer{ObservedIP: "10.0.0.3"})

	listed := peers.list()
	if len(listed) != 2 || listed[0].NodeID != "alpha" || listed[0].ObservedIP != "10.0.0.2" || listed[1].NodeID != "zeta" {
		t.Fatalf("listed peers %#v", listed)
	}
	listed[0].ObservedIP = "changed"
	if peer, _ := peers.peer("alpha"); peer.ObservedIP != "10.0.0.2" {
		t.Fatalf("list exposed internal state, peer %#v", peer)
	}
	if hosts := peers.masterHosts(); !slices.Equal(hosts, []string{"10.0.0.100", "master.lan"}) {
		t.Fatalf("master hosts %v", hosts)
	}
}

func TestSecuritySummaryListsClusterPeersOnlyWhereRecorded(t *testing.T) {
	testCluster := newSecurityTestCluster(t)
	testCluster.master.security.recordRegisteredPeer(registeredClusterPeer("worker", "https://worker.lan:8443", "10.0.0.7:51234", "master.lan:8443"))

	masterSummary := serveSecurityRequest(testCluster.master, http.MethodGet, securitySitePath+"/summary", "", "")
	if masterSummary.Code != http.StatusOK {
		t.Fatalf("master summary status %d: %s", masterSummary.Code, masterSummary.Body)
	}
	listed := decodeRecorded[securitySummary](t, masterSummary.Body.Bytes()).ClusterPeers
	want := securityClusterPeer{NodeID: "worker", DialHost: "worker.lan", ObservedIP: "10.0.0.7", MasterHost: "master.lan"}
	if len(listed) != 1 || listed[0] != want {
		t.Fatalf("master summary peers %#v", listed)
	}

	slaveSummary := serveSecurityRequest(testCluster.master, http.MethodGet, masterRelayPath("summary"), "", "")
	if !strings.Contains(slaveSummary.Body.String(), `"cluster_peers":[]`) {
		t.Fatalf("slave summary should list no peers: %s", slaveSummary.Body)
	}
}

func TestNilSecurityClusterPeersAreEmpty(t *testing.T) {
	var peers *securityClusterPeers
	peers.record(securityClusterPeer{NodeID: "worker"})
	if _, ok := peers.peer("worker"); ok || len(peers.list()) != 0 || peers.list() == nil {
		t.Fatal("nil peers must stay empty and list as an empty slice")
	}
}

func TestSecurityClusterPeersRecordAndListConcurrently(t *testing.T) {
	peers := newSecurityClusterPeers()
	var wait sync.WaitGroup
	for index := range 16 {
		wait.Go(func() {
			peers.record(securityClusterPeer{NodeID: fmt.Sprintf("node-%d", index%4), ObservedIP: fmt.Sprintf("10.0.0.%d", index)})
			_ = peers.list()
			_ = peers.masterHosts()
		})
	}
	wait.Wait()
	if len(peers.list()) != 4 {
		t.Fatalf("peers %#v", peers.list())
	}
}
