package vllm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Detector interface {
	Detect(context.Context) (Detection, error)
	DevicePresent(device string) bool
}

type ArtifactDownloader interface {
	Download(context.Context, Artifact, string, func(int64)) error
}

type EnvironmentInstaller interface {
	Install(context.Context, Profile, map[string]string, string, func(string) error) error
	InstallGGUFPlugin(ctx context.Context, profile Profile, environmentPath string) error
}

type SmokeTester interface {
	Test(context.Context, Profile, string) error
	DeviceUsable(ctx context.Context, profileID string, environmentPath string) bool
}

type ManagerOptions struct {
	DataDir                   string
	DefaultProfile            string
	ManifestSource            ManifestSource
	Detector                  Detector
	Downloader                ArtifactDownloader
	Installer                 EnvironmentInstaller
	SmokeTester               SmokeTester
	RuntimeLauncher           RuntimeLauncher
	AllowTrustRemoteCode      bool
	AllowTrustRequestMMKwargs bool
	AllowExternalTools        bool
	AllowDynamicLoRA          bool
	OCIRunAsImageUser         bool
	DisableRecovery           bool
	InstallSettings           InstallSettings
	AvailableSpace            AvailableSpace
	UnverifiedPackages        func(InstallSettings) ManifestSource
}

type Manager struct {
	mu            sync.Mutex
	manifestMu    sync.Mutex
	options       ManagerOptions
	dataDir       string
	job           InitializationJob
	worker        *initializationWorker
	active        activeEnvironment
	runtimes      map[RuntimeKind]*runtimeProcess
	pendingLoads  map[RuntimeKind]*pendingLoad
	startLimits   startLimits
	closed        bool
	workers       sync.WaitGroup
	closeWait     time.Duration
	now           func() time.Time
	jobWriter     func(string, any, os.FileMode) error
	launchOptions LaunchOptions

	environmentLeases map[string]int
	deviceCheck       deviceCheck
	background        context.Context
	stopBackground    context.CancelFunc
}

type initializationWorker struct {
	jobID  string
	cancel context.CancelFunc
}

type activeEnvironment struct {
	ProfileID       string   `json:"profile_id"`
	VLLMVersion     string   `json:"vllm_version"`
	ManifestSHA256  string   `json:"manifest_sha256"`
	Path            string   `json:"path"`
	InstallMethod   string   `json:"install_method,omitempty"`
	OCIImage        string   `json:"oci_image,omitempty"`
	ContainerEngine string   `json:"container_engine,omitempty"`
	Devices         []string `json:"devices,omitempty"`
	InstallJobID    string   `json:"install_job_id,omitempty"`
	ManifestTrust   string   `json:"manifest_trust,omitempty"`
	Device          string   `json:"device,omitempty"`
	DeviceMissing   bool     `json:"device_missing,omitempty"`
	DeviceUnusable  bool     `json:"device_unusable,omitempty"`
	Proof           string   `json:"proof,omitempty"`

	GGUFPlugin ggufPluginState `json:"gguf_plugin,omitzero"`
}

func (active activeEnvironment) installedByJob(jobID string) bool {
	return active.InstallJobID == "" || active.InstallJobID == jobID
}

func (active activeEnvironment) proof() string {
	return valueOrDefault(active.Proof, installProofFor(active.InstallMethod))
}

type environmentMarker struct {
	ProfileID       string    `json:"profile_id"`
	VLLMVersion     string    `json:"vllm_version"`
	ManifestSHA256  string    `json:"manifest_sha256"`
	CreatedAt       time.Time `json:"created_at"`
	InstallMethod   string    `json:"install_method,omitempty"`
	OCIImage        string    `json:"oci_image,omitempty"`
	ContainerEngine string    `json:"container_engine,omitempty"`
	Devices         []string  `json:"devices,omitempty"`
}

func NewManager(options ManagerOptions) (*Manager, error) {
	if strings.TrimSpace(options.DataDir) == "" {
		return nil, fmt.Errorf("vLLM data directory is required")
	}
	if options.ManifestSource == nil || options.Detector == nil || options.Downloader == nil || options.Installer == nil || options.SmokeTester == nil {
		return nil, fmt.Errorf("vLLM manifest, detector, downloader, installer, and smoke tester are required")
	}
	dataDir, err := filepath.Abs(options.DataDir)
	if err != nil {
		return nil, err
	}
	if err := ensurePrivateDirectory(dataDir); err != nil {
		return nil, err
	}
	for _, name := range []string{"state", "environments", "staging"} {
		if err := ensurePrivateDirectory(filepath.Join(dataDir, name)); err != nil {
			return nil, err
		}
	}
	background, stopBackground := context.WithCancel(context.Background())
	manager := &Manager{
		options:      options,
		dataDir:      dataDir,
		runtimes:     map[RuntimeKind]*runtimeProcess{},
		pendingLoads: map[RuntimeKind]*pendingLoad{},
		startLimits:  defaultStartLimits(),
		closeWait:    10 * time.Second,
		now:          time.Now,
		jobWriter:    writeJSONAtomic,

		environmentLeases: map[string]int{},
		background:        background,
		stopBackground:    stopBackground,
	}
	if manager.options.DefaultProfile == "" {
		manager.options.DefaultProfile = "auto"
	}
	if manager.options.RuntimeLauncher == nil {
		manager.options.RuntimeLauncher = ExecRuntimeLauncher{}
	}
	if manager.options.UnverifiedPackages == nil {
		manager.options.UnverifiedPackages = unverifiedPackagesForThisHost
	}
	if err := errors.Join(manager.clearRuntimeTemporaryDirectory(), manager.loadPersistentState()); err != nil {
		stopBackground()
		return nil, err
	}
	manager.checkDeviceAtStart()
	if !options.DisableRecovery && (manager.job.State == JobQueued || manager.job.State == JobRunning) {
		manager.resumeInitialization()
	}
	manager.removeUnusedEnvironmentsInBackground()
	return manager, nil
}
