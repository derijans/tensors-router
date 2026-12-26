package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"tensors-router/internal/backendsettings"
	"tensors-router/internal/config"
	routerupdate "tensors-router/internal/update"
)

var errBackendsManagedInWebUI = errors.New("this node takes its backends from the router database, so a downloaded binary would not be used; install backends in the Backend runtimes tab of the WebUI, or set backend.force_disable_backend_management: true to use config.yaml again")

func runDownload(args []string) error {
	flags := flag.NewFlagSet("download", flag.ContinueOnError)
	configPath := flags.String("config", "config.yaml", "config file")
	securityProfile := flags.String("security-profile", "", "security profile")
	if err := flags.Parse(args); err != nil {
		return err
	}

	profileOverride := config.ResolveSecurityProfile(*securityProfile, os.Getenv("TENSORS_ROUTER_SECURITY_PROFILE"))
	loadOptions, err := environmentLoadOptions(profileOverride)
	if err != nil {
		return err
	}
	cfg, err := config.LoadWithOptions(*configPath, loadOptions)
	if err != nil {
		return err
	}
	if err := refuseDownloadOfManagedBackends(context.Background(), cfg); err != nil {
		return err
	}

	paths, err := routerupdate.NewManager(cfg).DownloadedPaths(context.Background())
	if err != nil {
		return err
	}
	for _, path := range paths {
		fmt.Printf("downloaded %s\n", path)
	}
	return nil
}

func refuseDownloadOfManagedBackends(ctx context.Context, cfg config.Config) error {
	if cfg.Backend.ForceDisableBackendManagement {
		return nil
	}
	management, err := backendsettings.ReadSwitchFile(ctx, cfg.Cluster.DatabasePath)
	if err != nil {
		return fmt.Errorf("read the backend management switch from the router database: %w", err)
	}
	if backendsettings.Decide(management, false).Source == backendsettings.SourceDatabase {
		return errBackendsManagedInWebUI
	}
	return nil
}
