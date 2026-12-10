package proxy

import (
	"context"
	"time"

	"tensors-router/internal/buildinfo"
	"tensors-router/internal/cluster"
)

const nodeSnapshotRuntimeProbeTimeout = 2 * time.Second

func (service *Service) NodeSnapshot(ctx context.Context) (cluster.Snapshot, error) {
	if service.registry != nil {
		probeCtx, cancel := context.WithTimeout(ctx, nodeSnapshotRuntimeProbeTimeout)
		defer cancel()
		snapshot := service.registry.Snapshot()
		snapshot.Models = service.benchmarks.decorate(service.modelsWithRuntimeState(probeCtx, snapshot.Models))
		return snapshot, nil
	}
	models, err := service.catalog.List()
	if err != nil {
		return cluster.Snapshot{}, err
	}
	return cluster.Snapshot{
		NodeID:                 "local",
		Models:                 service.benchmarks.decorate(cluster.LocalModelsWithBackendMode(models, "local", "", cluster.SourceLocal, service.backendMode)),
		ProtocolVersion:        cluster.ProtocolVersion,
		MinimumProtocolVersion: cluster.MinimumProtocolVersion,
		BuildVersion:           buildinfo.Current().Version,
	}, nil
}
