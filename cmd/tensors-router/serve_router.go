package main

import (
	"tensors-router/internal/auth"
	"tensors-router/internal/config"
	"tensors-router/internal/hardware"
	"tensors-router/internal/memoryfit"
	"tensors-router/internal/offloadsettings"
	"tensors-router/internal/proxy"
	"tensors-router/internal/proxy/backendruntimes"
	"tensors-router/internal/transportbody"
)

func (runtime *serveRuntime) createBackendFamilies() error {
	runtime.launchProfiles = launchProfiles{startSettings: runtime.backendSettings.Effective, installations: runtime.backendManagement.Selections()}
	assembly := backendAssembly{
		cfg:            runtime.cfg,
		profiles:       runtime.launchProfiles,
		mcpReconciler:  runtime.mcpReconciler,
		videoFFmpegDir: llamaVideoFFmpegDir(runtime.ffmpeg),
	}
	families, shutdowns, err := assembly.create()
	if err != nil {
		return err
	}
	modelPolicy := vllmClientConfig(runtime.arguments.configPath, runtime.cfg.VLLM).ModelPolicy()
	for mode, family := range vllmBackendFamilies(runtime.vllm, runtime.cfg.Models.ConfigDir, modelPolicy) {
		families[mode] = family
	}
	runtime.backendFamilies = families
	runtime.shutdownBackends = shutdowns
	return nil
}

func (runtime *serveRuntime) newAuthPolicy() (*auth.Policy, error) {
	return auth.NewPolicy(auth.PolicyConfig{
		AllowedCIDRs: runtime.cfg.Server.AllowedCIDRs,
		Profile:      runtime.cfg.Security.Profile,
		Keys:         runtime.credentials.live,
	})
}

func (runtime *serveRuntime) startRouter(shutdownRequested chan<- struct{}) {
	fileRoots := modelFileRoots(runtime.cfg.Models.FileRoots, runtime.downloaderCapability)
	runtime.startupLogger.Printf("model file roots=%q", fileRoots)
	runtime.router = proxy.NewService(runtime.serviceConfig(fileRoots, shutdownRequested))
	runtime.backendManagement.ConnectRuntimes(runtime.router)
	runtime.backendManagement.StartUpdateChecks()
	runtime.router.ResumeVLLMConversions()
	runtime.router.RecordInvalidMCPConfigs(runtime.invalidMCPConfigs)
	runtime.router.RecordConfigWarnings(append(append(append([]string{}, runtime.cfg.Warnings...), runtime.stores.handle.Warnings()...), runtime.credentials.warnings...))
}

func (runtime *serveRuntime) serviceConfig(fileRoots []string, shutdownRequested chan<- struct{}) proxy.ServiceConfig {
	cfg := runtime.cfg
	stores := runtime.stores
	return proxy.ServiceConfig{
		BackendMode:              cfg.Backend.Mode,
		BackendFamilies:          runtime.backendFamilies,
		Catalog:                  runtime.catalog,
		Registry:                 runtime.registry,
		ClusterCredentials:       runtime.credentials.live,
		ClusterClient:            runtime.clusterClient,
		PeerTransport:            runtime.credentials.peers,
		ClusterRole:              cfg.Cluster.Role,
		NodeID:                   cfg.Cluster.NodeID,
		NodeURL:                  cfg.Cluster.PublicURL,
		MasterURL:                cfg.Cluster.MasterURL,
		SlaveURLs:                cfg.Cluster.SlaveURLs,
		ConfigDir:                cfg.Models.ConfigDir,
		MCPReconciler:            runtime.mcpReconciler,
		MCPGateway:               runtime.mcpGateway,
		FileRoots:                fileRoots,
		AssetIndex:               runtime.assetIndex,
		ConcurrentAssetTransfers: cfg.Models.ConcurrentAssetTransfers,
		BackendBinaryPaths: map[string]string{
			"vllm": vllmBinaryPathForState(runtime.arguments.configPath, cfg.VLLM.BinaryLocation),
		},
		BackendInstallations: runtime.launchProfiles.installationSources(),
		DrainTimeout:         cfg.Limits.DrainTimeout,
		BackendRuntimes: backendruntimes.Config{
			Management:     runtime.backendManagement,
			Settings:       runtime.backendSettings,
			ReadConfigFile: runtime.arguments.readConfigFile,
		},
		RecipeStore:               stores.recipes,
		BenchmarkStore:            stores.benchmarks,
		ModelStateStore:           stores.modelState,
		RoutingGroups:             stores.routingGroups,
		GuardianModels:            stores.guardianModels,
		LendingFileValues:         cfg.Cluster.LendingFileValues,
		LendingSettingsStore:      offloadsettings.NewStore(stores.handle.DB(), stores.handle.Reader()),
		OffloadDecisionStore:      stores.offloadDecisions,
		AnalyticsStore:            stores.analytics,
		RouterStore:               stores.handle,
		LoadCaptureStore:          stores.loadCaptures,
		LoadErrorStore:            stores.loadErrors,
		MemorySampleStore:         stores.memorySamples,
		MemoryFitThresholds:       memoryFitThresholds(cfg.MemoryFit),
		LoadCaptureMaxOutputBytes: cfg.Analytics.LoadCaptureMaxOutputMB * 1024 * 1024,
		VRAMAnalyticsEnabled:      cfg.Analytics.Enabled && cfg.Analytics.VRAMEnabled,
		VRAMSampleInterval:        cfg.Analytics.VRAMSampleInterval,
		MemorySource:              hardware.NewNodeMemorySource(),
		Downloader:                runtime.downloader,
		DownloaderCapability:      runtime.downloaderCapability,
		VLLM:                      runtime.vllm,
		VLLMUnavailableReason:     runtime.vllmUnavailableReason,
		VLLMDataDir:               vllmClientConfig(runtime.arguments.configPath, cfg.VLLM).DataDir,
		VLLMInstallSettings:       runtime.vllmInstallSettings,
		VLLMDynamicLoRAEnabled:    cfg.VLLM.DynamicLoRAEnabled,
		VLLMEEPEnabled:            cfg.VLLM.EEPEnabled,
		FFmpeg:                    runtime.ffmpeg,
		FFmpegScratchDir:          cfg.FFmpeg.ScratchDir,
		Logger:                    runtime.logger,
		Shutdown:                  routerShutdownFunc(cfg, storedCredentialCoverage(runtime.credentials.live.Current()).Admin, shutdownRequested),
		TransportLimits: transportbody.Limits{
			ReplayBufferBytes: cfg.Limits.ReplayBufferMB * transportbody.MiB,
			MemoryBudgetBytes: cfg.Limits.MemoryBudgetMB * transportbody.MiB,
			MaxRequestBytes:   cfg.Limits.MaxStreamRequestGB * transportbody.GiB,
			MaxResponseBytes:  cfg.Limits.MaxStreamResponseGB * transportbody.GiB,
			SelectorScanBytes: cfg.Limits.SelectorScanMB * transportbody.MiB,
		},
		MaxControlBodyBytes:  cfg.Limits.MaxControlBodyMB * transportbody.MiB,
		SeparateRuntimeLimit: cfg.Limits.SeparateRuntimes,
		MetricsEnabled:       cfg.Metrics.Enabled,
		Security: proxy.SecurityConfig{
			Credentials:          runtime.credentials.live,
			DefaultIdentityHosts: defaultIdentityHosts(cfg),
			Listeners:            runtime.securityListeners(),
			Profile:              runtime.securityProfileControl(),
			Cluster:              securityClusterSettings(cfg),
		},
	}
}

func memoryFitThresholds(memoryFit config.MemoryFitConfig) memoryfit.Thresholds {
	return memoryfit.Thresholds{
		DeepSpillFraction: float64(memoryFit.DeepSpillPercent) / 100,
		TightHeadroomMB:   float64(memoryFit.TightHeadroomMB),
	}
}
