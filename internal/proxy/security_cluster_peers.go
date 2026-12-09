package proxy

import (
	"slices"
	"strings"
	"sync"
)

type securityClusterPeer struct {
	NodeID     string `json:"node_id"`
	DialHost   string `json:"dial_host,omitempty"`
	ObservedIP string `json:"observed_ip,omitempty"`
	MasterHost string `json:"master_host,omitempty"`
}

type securityClusterPeers struct {
	mu    sync.RWMutex
	peers map[string]securityClusterPeer
}

func newSecurityClusterPeers() *securityClusterPeers {
	return &securityClusterPeers{peers: map[string]securityClusterPeer{}}
}

func registeredClusterPeer(nodeID string, nodeURL string, remoteAddr string, requestHost string) securityClusterPeer {
	return securityClusterPeer{
		NodeID:     strings.TrimSpace(nodeID),
		DialHost:   urlCertificateHost(nodeURL),
		ObservedIP: observedPeerIP(remoteAddr),
		MasterHost: certificateHost(requestHost),
	}
}

func (peers *securityClusterPeers) record(peer securityClusterPeer) {
	if peers == nil || peer.NodeID == "" {
		return
	}
	peers.mu.Lock()
	defer peers.mu.Unlock()
	peers.peers[peer.NodeID] = peer
}

func (peers *securityClusterPeers) peer(nodeID string) (securityClusterPeer, bool) {
	if peers == nil {
		return securityClusterPeer{}, false
	}
	peers.mu.RLock()
	defer peers.mu.RUnlock()
	peer, ok := peers.peers[nodeID]
	return peer, ok
}

func (peers *securityClusterPeers) list() []securityClusterPeer {
	if peers == nil {
		return []securityClusterPeer{}
	}
	peers.mu.RLock()
	listed := make([]securityClusterPeer, 0, len(peers.peers))
	for _, peer := range peers.peers {
		listed = append(listed, peer)
	}
	peers.mu.RUnlock()
	slices.SortFunc(listed, func(left, right securityClusterPeer) int { return strings.Compare(left.NodeID, right.NodeID) })
	return listed
}

func (peers *securityClusterPeers) masterHosts() []string {
	hosts := []string{}
	for _, peer := range peers.list() {
		if peer.MasterHost != "" && !slices.Contains(hosts, peer.MasterHost) {
			hosts = append(hosts, peer.MasterHost)
		}
	}
	return hosts
}
