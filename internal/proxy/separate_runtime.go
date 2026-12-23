package proxy

import (
	"context"
	"path/filepath"
	"strings"

	"tensors-router/internal/catalog"
)

type separateBackendFactory func(name string, lane SeparatePoolLane) (Backend, error)

type separateManagedBackend interface {
	Start(context.Context) error
}

type separateStoppableBackend interface {
	Stop(context.Context) error
}

type separateEndpointReleaser interface {
	ReleaseEndpoint()
}

func (service *Service) tryAcquireSeparateConfig(mode string, ctx context.Context, modelID string, configFilename string, readiness backendReadiness, options modelConfigAcquireOptions) (handled bool, runtime *backendRuntime, release func(), loadedFresh bool, err error) {
	request, separate, err := service.separateEntryRequestFor(ctx, mode, modelID, configFilename, readiness)
	if err != nil || !separate {
		return separate, nil, nil, false, err
	}
	runtime, release, loadedFresh, err = service.acquireSeparateConfig(ctx, request, options)
	return true, runtime, release, loadedFresh, err
}

func (service *Service) configRunsSeparate(ctx context.Context, mode string, configFilename string, readiness backendReadiness) bool {
	_, separate, _ := service.separateEntryRequestFor(ctx, mode, "", configFilename, readiness)
	return separate
}

func (service *Service) separateEntryRequestFor(ctx context.Context, mode string, modelID string, configFilename string, readiness backendReadiness) (request separateEntryRequest, separate bool, err error) {
	if service.separatePool == nil || strings.TrimSpace(configFilename) == "" || service.configDir == "" {
		return separateEntryRequest{}, false, nil
	}
	resolvedMode, err := service.resolveBackendMode(mode)
	if err != nil {
		return separateEntryRequest{}, false, err
	}
	family := service.backendFamilies[resolvedMode]
	if family == nil || family.separateBackend == nil {
		return separateEntryRequest{}, false, nil
	}
	model, cataloged := service.catalogModelForFilename(configFilename)
	if !cataloged {
		return separateEntryRequest{}, false, nil
	}
	metadata, err := catalog.LoadRuntimeConfig(filepath.Join(service.configDir, configFilename))
	if err != nil {
		return separateEntryRequest{}, false, err
	}
	placement, err := service.separatePlacementFor(ctx, resolvedMode, readiness, metadata, model)
	if err != nil {
		return separateEntryRequest{}, true, err
	}
	return separateEntryRequest{family: family, modelID: modelID, configFilename: configFilename, readiness: readiness, placement: placement}, placement.runSeparate, nil
}

func (service *Service) acquireSeparateConfig(ctx context.Context, request separateEntryRequest, options modelConfigAcquireOptions) (*backendRuntime, func(), bool, error) {
	entry, evicted, err := service.separatePool.reserveEntry(request)
	service.teardownSeparateEntries(ctx, evicted)
	if err != nil {
		return nil, nil, false, err
	}
	release, loadedFresh, err := service.startAndAcquireSeparateEntry(ctx, entry, request, options)
	evicted, stillPooled := service.separatePool.releasePin(entry)
	service.teardownSeparateEntries(ctx, evicted)
	if !stillPooled {
		if release != nil {
			release()
		}
		service.teardownSeparateEntry(ctx, entry)
		return entry.runtime, nil, false, errSeparateRuntimePoolClosed
	}
	if err != nil {
		return entry.runtime, nil, false, err
	}
	service.applySeparateRuntimeTriggers(ctx, entry.mode, entry.filename, request.modelID)
	return entry.runtime, release, loadedFresh, nil
}

func (service *Service) startAndAcquireSeparateEntry(ctx context.Context, entry *separateRuntimeEntry, request separateEntryRequest, options modelConfigAcquireOptions) (func(), bool, error) {
	if starter, ok := entry.runtime.backend.(separateManagedBackend); ok {
		if err := starter.Start(ctx); err != nil {
			return nil, false, err
		}
	}
	return service.acquireModelConfigWithOptions(entry.runtime, ctx, request.modelID, request.configFilename, request.readiness, options)
}

func (service *Service) separateRuntimeBindings(bindings []runtimeBinding) []runtimeBinding {
	if service.separatePool == nil {
		return bindings
	}
	for _, entry := range service.separatePool.snapshot() {
		backendID := separateBackendIDForMode(entry.mode)
		if backendID == "" {
			continue
		}
		bindings = append(bindings, runtimeBinding{backendID: backendID, lane: entry.unloadLaneLabel(), runtime: entry.runtime})
	}
	return bindings
}

func separateBackendIDForMode(mode string) string {
	switch mode {
	case BackendModeKobold:
		return backendIDKoboldCPP
	case BackendModeLlamaSDCPP:
		return backendIDLlamaServer
	default:
		return ""
	}
}
