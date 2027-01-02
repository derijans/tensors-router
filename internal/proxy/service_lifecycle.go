package proxy

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"strings"
	"time"

	"tensors-router/internal/backendmode"
	"tensors-router/internal/cluster"
	"tensors-router/internal/hardware"
	"tensors-router/internal/memoryfit"
	"tensors-router/internal/proxy/backendruntimes"
	"tensors-router/internal/proxy/downloads"
	"tensors-router/internal/proxy/vllmconvert"
	"tensors-router/internal/proxy/vllminstall"
	"tensors-router/internal/transportbody"
)

func NewService(config ServiceConfig) *Service {
	config = config.withDefaults()
	logger := config.Logger
	backendMode, err := backendmode.Resolve("", config.BackendMode)
	if err != nil {
		backendMode = BackendModeKobold
	}
	backendFamilies := backendFamiliesFromConfig(config, backendMode)
	if backendFamilies[backendMode] == nil {
		for mode := range backendFamilies {
			backendMode = mode
			break
		}
	}
	service := &Service{
		backendMode:     backendMode,
		backendFamilies: backendFamilies,
		backendSwitch: &backendFamilySwitchState{
			changed: make(chan struct{}),
			mode:    backendMode,
		},
		catalog:                   config.Catalog,
		registry:                  config.Registry,
		clusterCredentials:        serviceClusterCredentials(config),
		clusterRole:               config.ClusterRole,
		nodeID:                    config.NodeID,
		nodeURL:                   strings.TrimSpace(config.NodeURL),
		masterURL:                 strings.TrimSpace(config.MasterURL),
		slaveURLs:                 append([]string{}, config.SlaveURLs...),
		configDir:                 strings.TrimSpace(config.ConfigDir),
		mcpReconciler:             config.MCPReconciler,
		mcpGateway:                config.MCPGateway,
		recipeStore:               config.RecipeStore,
		modelStateStore:           config.ModelStateStore,
		pendingModelUnloads:       map[string]context.CancelFunc{},
		routingGroups:             config.RoutingGroups,
		loadCaptureStore:          config.LoadCaptureStore,
		loadCaptureMaxOutputBytes: config.LoadCaptureMaxOutputBytes,
		loadErrorStore:            config.LoadErrorStore,
		hardware:                  config.Hardware,
		logger:                    logger,
		shutdown:                  config.Shutdown,
		sdcppJobs:                 newSdcppJobStore(),
		vllmResponses:             newVLLMResponseStore(),
		transportLimits:           config.TransportLimits.Normalized(),
		maxControlBodyBytes:       config.MaxControlBodyBytes,
		backendBinaryPaths:        copyStringMap(config.BackendBinaryPaths),
		backendInstallations:      maps.Clone(config.BackendInstallations),
		vllm:                      config.VLLM,
		vllmUnavailableReason:     strings.TrimSpace(config.VLLMUnavailableReason),
		vllmDynamicLoRAEnabled:    config.VLLMDynamicLoRAEnabled,
		vllmEEPEnabled:            config.VLLMEEPEnabled,
		ffmpeg:                    config.FFmpeg,
		comfyVideoJobs:            newComfyVideoJobStore(config.FFmpegScratchDir),
		client: &http.Client{
			Transport:     config.PeerTransport,
			Timeout:       0,
			CheckRedirect: returnRedirectToCaller,
		},
		backendRetryAttempts:          defaultBackendRetryAttempts,
		backendInferenceRetryAttempts: defaultBackendInferenceRetryAttempts,
		backendReadinessWait:          defaultBackendReadinessWait,
		backendRetryDelay:             defaultBackendRetryDelay,
		backendRetryMaxDelay:          defaultBackendRetryMaxDelay,
		clusterClient:                 serviceClusterClient(config),
	}
	service.transportBudget = transportbody.NewBudget(service.transportLimits.MemoryBudgetBytes)
	if service.hardware == nil {
		service.hardware = hardware.NewCache()
	}
	service.nodeMemory = config.MemorySource
	service.memoryFit = newMemoryFit(service, config.MemorySampleStore, config.MemoryFitThresholds, logger)
	if config.MetricsEnabled {
		service.metrics = newRouterMetrics(service.knownLocalModel)
	}
	service.analytics = newServiceAnalytics(config, service.loadAnalyticsSection)
	service.analytics.metrics = service.metrics
	service.storeDownload = &storeDownload{
		snapshotter: config.RouterStore,
		flush:       func(ctx context.Context) error { return service.analytics.store.Checkpoint(ctx) },
		nodeID:      config.NodeID,
	}
	config.Security.ManagedByMaster = service.clusterRole == cluster.RoleSlave
	service.security = newSecurityAdmin(config.Security, config.NodeID)
	service.securityNodes = newSecurityNodeRelay(service, config.Security.Credentials, service.security.clusterPeers(), config.Security.Cluster.PublicURL)
	service.webUI = newWebUIProxy(service, service.analytics)
	service.benchmarks = newBenchmarkRunner(service, config.BenchmarkStore, logger)
	service.downloads = downloads.New(downloadDeps{service: service}, config.Downloader, config.DownloaderCapability)
	service.assets = newAssetManager(service, assetManagerConfig{
		index:              config.AssetIndex,
		fileRoots:          config.FileRoots,
		downloader:         config.Downloader,
		concurrentTransfer: config.ConcurrentAssetTransfers,
		logger:             logger,
	})
	if err := service.clusterClient.AllowBaseURLs(service.knownClusterTargets()...); err != nil {
		service.logger.Printf("cluster target setup failed: %v", err)
	}
	service.separatePool = newSeparateRuntimePool(config.SeparateRuntimeLimit)
	service.offloadDecisions = config.OffloadDecisionStore
	service.lending = newLendingSettings(config.LendingFileValues, lendingOverrideStoreOrNil(config.LendingSettingsStore), service.applyLendingSettings)
	service.scheduler = newScheduler(service, service.analytics, decisionRecorderOrNil(config.OffloadDecisionStore), service.lending.snapshot().Settings, logger)
	service.backendReplacer = newBackendReplacer(service, config.DrainTimeout, logger)
	service.backendRuntimes = backendruntimes.New(nodeBackendsDeps{service: service}, config.BackendRuntimes, service.transportLimits.MaxRequestBytes, logger)
	service.vllmInstall = vllminstall.New(nodeBackendsDeps{service: service}, config.VLLM, config.VLLMInstallSettings, logger)
	service.vllmConvert = vllmconvert.New(vllmConvertDeps{nodeBackendsDeps{service: service}}, vllmconvert.Options{
		DataDir: config.VLLMDataDir, VLLM: config.VLLM, Downloader: config.Downloader, DownloaderUnavailable: config.DownloaderCapability.Reason,
	}, logger)
	service.idleUnloads = newIdleUnloader(service, logger, service.metrics.idleUnloaded)
	service.weightResidency = newImageWeightResidency(service)
	service.installStoredRoutingLinks(context.Background())
	service.guardians = newGuardianDirectory(config.GuardianModels)
	service.installStoredGuardianModels(context.Background())
	service.reloadLendingSettings(context.Background())
	service.routes = newRouteTable(service.requireClusterToken, service.controlRoutes(), service.siteRoutes(), service.nodeRoutes(), service.downloads.Routes(), service.benchmarks.routes(), service.assets.routes(), service.webUI.routes(), service.metricsRoutes(), service.memoryFitRoutes(), service.security.routes(), service.security.nodeRoutes(), service.securityNodes.routes(), service.backendRuntimes.Routes(), service.vllmInstall.Routes(), service.vllmConvert.Routes())
	return service
}

func (config ServiceConfig) withDefaults() ServiceConfig {
	if config.Logger == nil {
		config.Logger = log.Default()
	}
	config.ClusterRole = strings.TrimSpace(config.ClusterRole)
	if config.ClusterRole == "" {
		config.ClusterRole = cluster.RoleStandalone
	}
	config.NodeID = strings.TrimSpace(config.NodeID)
	if config.NodeID == "" {
		config.NodeID = "local"
	}
	if config.VRAMSampleInterval <= 0 {
		config.VRAMSampleInterval = 250 * time.Millisecond
	}
	if config.LoadCaptureMaxOutputBytes <= 0 {
		config.LoadCaptureMaxOutputBytes = 64 * 1024 * 1024
	}
	if config.MaxControlBodyBytes <= 0 {
		config.MaxControlBodyBytes = 8 * transportbody.MiB
	}
	if config.ConcurrentAssetTransfers <= 0 {
		config.ConcurrentAssetTransfers = 2
	}
	if config.DrainTimeout <= 0 {
		config.DrainTimeout = defaultDrainTimeout
	}
	if config.MemoryFitThresholds == (memoryfit.Thresholds{}) {
		config.MemoryFitThresholds = memoryfit.DefaultThresholds()
	}
	return config
}

func serviceClusterClient(config ServiceConfig) *cluster.Client {
	if config.ClusterClient != nil {
		return config.ClusterClient
	}
	return cluster.NewPeerClient(cluster.ClientOptions{Credentials: serviceClusterCredentials(config), Transport: config.PeerTransport})
}

func serviceClusterCredentials(config ServiceConfig) cluster.Credentials {
	if config.ClusterCredentials != nil {
		return config.ClusterCredentials
	}
	return cluster.StaticCredentials(config.ClusterToken)
}

func newServiceAnalytics(config ServiceConfig, loadSection func(configFilename string, readiness backendReadiness) string) *requestAnalytics {
	vramSource := config.VRAMSource
	var vramSampler *hardware.VRAMSampler
	if config.VRAMAnalyticsEnabled && vramSource == nil {
		vramSampler = hardware.NewVRAMSampler(hardware.NewVRAMReader(), config.VRAMSampleInterval)
		vramSource = vramSampler
	}
	return &requestAnalytics{
		store:        config.AnalyticsStore,
		vramEnabled:  config.VRAMAnalyticsEnabled,
		vramSource:   vramSource,
		vramSampler:  vramSampler,
		vramInterval: config.VRAMSampleInterval,
		nodeID:       config.NodeID,
		loadSection:  loadSection,
	}
}

func backendFamiliesFromConfig(config ServiceConfig, defaultMode string) map[string]*backendFamily {
	configs := map[string]BackendFamilyConfig{}
	for mode, family := range config.BackendFamilies {
		normalizedMode := backendmode.Normalize(mode)
		if !backendmode.Valid(normalizedMode) {
			continue
		}
		configs[normalizedMode] = family
	}
	if len(configs) == 0 {
		textBackend := config.TextBackend
		if textBackend == nil {
			textBackend = config.Backend
		}
		configs[defaultMode] = BackendFamilyConfig{
			TextBackend:          textBackend,
			EmbeddingsBackend:    textBackend,
			ImageBackend:         config.ImageBackend,
			TranscriptionBackend: textBackend,
		}
	}

	families := map[string]*backendFamily{}
	for mode, familyConfig := range configs {
		family := newBackendFamily(mode, familyConfig)
		if family != nil {
			families[mode] = family
		}
	}
	return families
}

func newBackendFamily(mode string, config BackendFamilyConfig) *backendFamily {
	textBackend := config.TextBackend
	if textBackend == nil {
		return nil
	}
	imageBackend := config.ImageBackend
	if imageBackend == nil || mode != BackendModeLlamaSDCPP {
		imageBackend = textBackend
	}
	sharedState := newActiveConfigState()
	textRuntime := &backendRuntime{backend: textBackend, state: sharedState, mode: mode, name: mode + "-text"}
	embeddingsRuntime := textRuntime
	if config.EmbeddingsBackend != nil && config.EmbeddingsBackend != textBackend {
		embeddingsRuntime = &backendRuntime{backend: config.EmbeddingsBackend, state: newActiveConfigState(), mode: mode, name: mode + "-embeddings"}
	}
	imageRuntime := textRuntime
	transcriptionRuntime := textRuntime
	if mode == BackendModeLlamaSDCPP && config.ImageBackend != nil {
		imageRuntime = &backendRuntime{backend: imageBackend, state: newActiveConfigState(), mode: mode, name: mode + "-image"}
	}
	if config.TranscriptionBackend != nil && config.TranscriptionBackend != textBackend {
		name := mode + "-speech"
		if mode == BackendModeLlamaSDCPP {
			name = mode + "-transcription"
		}
		transcriptionRuntime = &backendRuntime{backend: config.TranscriptionBackend, state: newActiveConfigState(), mode: mode, name: name}
	}
	return &backendFamily{
		mode:                 mode,
		textRuntime:          textRuntime,
		embeddingsRuntime:    embeddingsRuntime,
		imageRuntime:         imageRuntime,
		transcriptionRuntime: transcriptionRuntime,
		separateBackend:      config.SeparateBackend,
		start:                config.Start,
		stop:                 config.Stop,
		stopPrimary:          config.StopPrimary,
	}
}

func (service *Service) knownClusterTargets() []string {
	values := []string{service.nodeURL, service.masterURL}
	if service.registry != nil {
		values = append(values, service.registry.NodeURLs()...)
	}
	return values
}

func (service *Service) PreloadModel(ctx context.Context, modelID string) error {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return nil
	}
	model, ok, err := service.catalog.Resolve(modelID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("startup model %q was not found", modelID)
	}
	enabled, err := service.localModelEnabled(ctx, model.ID)
	if err != nil {
		return err
	}
	if !enabled {
		return fmt.Errorf("startup model %q is disabled", modelID)
	}
	if !modelSupportsTextLane(model) {
		return fmt.Errorf("startup model %q is not a text-lane model", modelID)
	}
	modelBackendMode, err := service.catalogModelBackendMode(model)
	if err != nil {
		return err
	}

	modelContext, cancelModelContext := context.WithTimeout(ctx, modelOperationTimeout)
	defer cancelModelContext()

	_, release, _, err := service.acquireModelConfigForBackendMode(modelBackendMode, modelContext, model.ID, model.Filename, readinessText, false)
	if err != nil {
		return err
	}
	release()
	return nil
}

func (service *Service) BeginDrain() {
	service.draining.Store(true)
	service.backendRuntimes.StopUploads()
	service.backendReplacer.stopWaiting()
}

func (service *Service) Draining() bool {
	return service.draining.Load()
}

func (service *Service) Close(ctx context.Context) error {
	service.backendRuntimes.StopUploads()
	err := errors.Join(service.backendReplacer.close(ctx), service.idleUnloads.close(ctx))
	service.weightResidency.close()
	err = errors.Join(err, service.scheduler.close(ctx))
	err = errors.Join(err, service.assets.close(ctx), service.vllmConvert.Close(ctx))
	service.vllmResponses.close()
	service.modelStateMu.Lock()
	for _, cancel := range service.pendingModelUnloads {
		cancel()
	}
	service.pendingModelUnloads = map[string]context.CancelFunc{}
	service.modelStateMu.Unlock()
	service.closeSeparateRuntimes(ctx)
	service.memoryFit.close()
	err = errors.Join(err, service.analytics.close(ctx))
	if service.modelStateStore != nil {
		err = errors.Join(err, service.modelStateStore.Close())
	}
	return err
}
