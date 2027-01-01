package proxy

import "tensors-router/internal/cluster"

type nodeBackendsDeps struct {
	service *Service
}

func (deps nodeBackendsDeps) SiteControlAllowed() bool {
	return deps.service.siteControlAllowed()
}

func (deps nodeBackendsDeps) ManagedByMaster() bool {
	return deps.service.clusterRole == cluster.RoleSlave
}

func (deps nodeBackendsDeps) NodeID() string {
	return deps.service.nodeID
}

func (deps nodeBackendsDeps) RemoteNodeURL(nodeID string) (string, bool) {
	if !deps.service.clusterMaster() {
		return "", false
	}
	return deps.service.remoteNodeURL(nodeID)
}

func (deps nodeBackendsDeps) ClusterClient() *cluster.Client {
	return deps.service.clusterClient
}

func (deps nodeBackendsDeps) Draining() bool {
	return deps.service.Draining()
}

func (deps nodeBackendsDeps) AdminTokenExists() bool {
	return deps.service.security.adminTokenExists()
}
