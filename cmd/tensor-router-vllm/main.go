package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"tensors-router/internal/backendrelease"
	"tensors-router/internal/buildinfo"
	"tensors-router/internal/diskspace"
	"tensors-router/internal/vllm"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(arguments []string, input io.Reader, output io.Writer) error {
	if len(arguments) == 1 && (arguments[0] == "version" || arguments[0] == "--version" || arguments[0] == "-v") {
		_, _ = fmt.Fprintln(output, buildinfo.Current())
		return nil
	}
	if len(arguments) == 1 && arguments[0] == "bootstrap-info" {
		digest, err := vllm.EmbeddedUVBootstrap()
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(output, "uv sha256:"+digest)
		return nil
	}
	if len(arguments) == 0 || arguments[0] == "help" || arguments[0] == "--help" || arguments[0] == "-h" {
		return usage(output)
	}
	if arguments[0] != "worker" {
		if arguments[0] == "profile-check" {
			return runProfileCheck(arguments[1:], output)
		}
		return fmt.Errorf("unknown command %q", arguments[0])
	}
	if !vllm.SupportedPlatform() {
		return fmt.Errorf("%s", vllm.UnsupportedReason())
	}
	configuration, err := parseWorkerConfig(arguments[1:])
	if err != nil {
		return err
	}
	dataDir, err := filepath.Abs(configuration.DataDir)
	if err != nil {
		return fmt.Errorf("resolve vLLM data directory: %w", err)
	}
	manager, err := vllm.NewManager(vllm.ManagerOptions{
		DataDir:                   dataDir,
		DefaultProfile:            configuration.DefaultProfile,
		ManifestSource:            authorizedManifestSource(configuration),
		Detector:                  vllm.SystemDetector{},
		Downloader:                vllm.HTTPArtifactDownloader{},
		Installer:                 vllm.UVEnvironmentInstaller{DataDir: dataDir},
		SmokeTester:               vllm.CommandSmokeTester{},
		AllowTrustRemoteCode:      configuration.AllowTrustRemoteCode,
		AllowTrustRequestMMKwargs: configuration.AllowTrustRequestMMKwargs,
		AllowExternalTools:        configuration.AllowExternalTools,
		AllowDynamicLoRA:          configuration.AllowDynamicLoRA,
		OCIRunAsImageUser:         configuration.OCIRunAsImageUser,
		InstallSettings:           configuration.InstallSettings(),
		AvailableSpace:            diskspace.Available,
	})
	if err != nil {
		return err
	}
	return vllm.ServeWorker(manager, input, output)
}

func authorizedManifestSource(configuration vllm.ClientConfig) vllm.ManifestSource {
	switch {
	case configuration.TUFRepositoryURL != "":
		return vllm.FallbackManifestSource{
			Primary:  vllm.TUFManifestSource{RepositoryURL: configuration.TUFRepositoryURL, TrustedRootPath: configuration.TUFRootPath, TrustedRoot: backendrelease.TrustedRoot(), TargetPath: configuration.ManifestPath, CacheDir: configuration.DataDir + "/tuf"},
			Fallback: vllm.EmbeddedManifestSource{},
		}
	case configuration.ManifestPath != "":
		return vllm.AuthorizedManifestFile{Path: configuration.ManifestPath, Authorization: vllm.ArtifactAuthorization{Length: configuration.ManifestSize, SHA256: configuration.ManifestSHA256}}
	default:
		return vllm.NoAuthorizedManifestSource{}
	}
}

func usage(output io.Writer) error {
	_, err := fmt.Fprintln(output, "Usage: tensor-router-vllm worker --data-dir PATH --profile PROFILE --manifest TARGET --tuf-repository-url URL --tuf-root PATH --allow-unverified-install BOOL")
	return err
}
