package main

import (
	"errors"
	"os"
	"strings"
	"testing"

	"tensors-router/internal/backendsettings"
)

func TestDownloadRefusesWhenTheDatabaseDecides(t *testing.T) {
	site := newServeSite(t, "")
	site.enableManagement(t, site.portableDefaults(), backendsettings.Values{})
	if err := runDownload([]string{"-config", site.configPath}); !errors.Is(err, errBackendsManagedInWebUI) {
		t.Fatalf("download error = %v", err)
	}
}

func TestDownloadRunsWhenTheConfigFileDecides(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T, serveSite){
		"no database yet": func(*testing.T, serveSite) {},
		"force switch over an enabled database": func(t *testing.T, site serveSite) {
			site.enableManagement(t, site.portableDefaults(), backendsettings.Values{})
			site.writeConfig(t, "backend:\n  force_disable_backend_management: true\n"+unreachableUpdateSource)
		},
	} {
		t.Run(name, func(t *testing.T) {
			site := newServeSite(t, unreachableUpdateSource)
			prepare(t, site)
			_, before := os.Stat(site.databasePath())
			if err := runDownload([]string{"-config", site.configPath}); err == nil || !strings.Contains(err.Error(), "127.0.0.1:1") {
				t.Fatalf("download did not reach its source: %v", err)
			}
			if _, after := os.Stat(site.databasePath()); os.IsNotExist(before) != os.IsNotExist(after) {
				t.Fatal("download created the router database")
			}
		})
	}
}
