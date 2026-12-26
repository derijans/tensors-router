package backendruntimes

import "tensors-router/internal/cluster"

type Deps interface {
	SiteControlAllowed() bool
	ManagedByMaster() bool
	NodeID() string
	RemoteNodeURL(nodeID string) (nodeURL string, known bool)
	ClusterClient() *cluster.Client
	Draining() bool
	AdminTokenExists() bool
}
