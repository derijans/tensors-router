package proxy

import "tensors-router/internal/cluster"

type backendRuntimesDeps struct {
	service *Service
}

func (deps backendRuntimesDeps) SiteControlAllowed() bool {
	return deps.service.siteControlAllowed()
}

func (deps backendRuntimesDeps) ManagedByMaster() bool {
	return deps.service.clusterRole == cluster.RoleSlave
}

func (deps backendRuntimesDeps) NodeID() string {
	return deps.service.nodeID
}

func (deps backendRuntimesDeps) RemoteNodeURL(nodeID string) (string, bool) {
	if !deps.service.clusterMaster() {
		return "", false
	}
	return deps.service.remoteNodeURL(nodeID)
}

func (deps backendRuntimesDeps) ClusterClient() *cluster.Client {
	return deps.service.clusterClient
}

func (deps backendRuntimesDeps) Draining() bool {
	return deps.service.Draining()
}

func (deps backendRuntimesDeps) AdminTokenExists() bool {
	return deps.service.security.adminTokenExists()
}
