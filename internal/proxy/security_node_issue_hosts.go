package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"tensors-router/internal/certgen"
)

var errNoNodeCertificateHosts = errors.New("no certificate hosts are known for this node; enter them explicitly")

type securityNodeReportedHosts struct {
	DefaultHosts []string `json:"default_hosts"`
}

func (relay *securityNodeRelay) suggestedNodeHosts(ctx context.Context, node securityNodeClient) ([]string, error) {
	raw, err := node.exchange(ctx, http.MethodGet, "summary", nil)
	if err != nil {
		return nil, err
	}
	var reported securityNodeReportedHosts
	if err := json.Unmarshal(raw.Body, &reported); err != nil {
		return nil, err
	}
	peer, _ := relay.peers.peer(node.nodeID)
	reachableHosts := certgen.MergeHosts([]string{urlCertificateHost(node.nodeURL), peer.ObservedIP})
	hosts := certgen.MergeHosts(relay.withoutMasterHosts(reported.DefaultHosts, reachableHosts), reachableHosts)
	if len(hosts) == 0 {
		return nil, errNoNodeCertificateHosts
	}
	return hosts, nil
}

func (relay *securityNodeRelay) withoutMasterHosts(reportedHosts []string, reachableHosts []string) []string {
	masterHosts := append(relay.peers.masterHosts(), relay.masterPublicHost)
	kept := make([]string, 0, len(reportedHosts))
	for _, host := range reportedHosts {
		if containsFoldedHost(masterHosts, host) && !containsFoldedHost(reachableHosts, host) && !containsFoldedHost(certgen.LoopbackHosts(), host) {
			continue
		}
		kept = append(kept, host)
	}
	return kept
}

func containsFoldedHost(hosts []string, host string) bool {
	host = certgen.UnbracketHost(host)
	return host != "" && slices.ContainsFunc(hosts, func(candidate string) bool { return strings.EqualFold(certgen.UnbracketHost(candidate), host) })
}
