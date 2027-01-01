package vllminstall

import (
	"context"
	"errors"
	"log"

	"tensors-router/internal/cluster"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
)

var errCompanionUnavailable = errors.New("vllm companion is unavailable")

type Deps interface {
	SiteControlAllowed() bool
	ManagedByMaster() bool
	NodeID() string
	RemoteNodeURL(nodeID string) (nodeURL string, known bool)
	ClusterClient() *cluster.Client
	AdminTokenExists() bool
}

type Component struct {
	deps     Deps
	vllm     vllm.Service
	settings func() vllm.InstallSettings
	logger   *log.Logger
}

func New(deps Deps, service vllm.Service, settings func() vllm.InstallSettings, logger *log.Logger) *Component {
	if settings == nil {
		settings = func() vllm.InstallSettings { return vllm.InstallSettings{} }
	}
	return &Component{deps: deps, vllm: service, settings: settings, logger: logger}
}

func (component *Component) profiles(ctx context.Context, request siteapi.BackendInitializationRequest) (any, error) {
	settings := component.settings()
	profiles, err := component.vllm.InstallProfiles(ctx, settings)
	if err != nil {
		return nil, err
	}
	return siteapi.BackendInstallProfiles{
		NodeID:                   component.deps.NodeID(),
		BackendID:                request.BackendID,
		UnverifiedInstallAllowed: settings.AllowUnverified,
		Profiles:                 append([]vllm.InstallProfile{}, profiles...),
	}, nil
}

func (component *Component) start(ctx context.Context, request siteapi.BackendInitializationRequest) (any, error) {
	settings := component.settings()
	job, err := component.vllm.StartInitialization(ctx, vllm.InitRequest{Profile: request.Profile, Settings: &settings})
	component.logger.Printf("vLLM install requested profile=%q unverified_allowed=%t error=%v", request.Profile, settings.AllowUnverified, err)
	return job, err
}

func (component *Component) cancel(ctx context.Context, _ siteapi.BackendInitializationRequest) (any, error) {
	job, err := component.vllm.CancelInitialization(ctx)
	component.logger.Printf("vLLM install cancellation requested error=%v", err)
	return job, err
}
