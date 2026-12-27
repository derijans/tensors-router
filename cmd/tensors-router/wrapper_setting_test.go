package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendlaunch"
	"tensors-router/internal/config"
	"tensors-router/internal/siteapi"
)

func writeWrapperFile(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".exe")
	if err := os.WriteFile(path, []byte("program"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEveryBackendIsLaunchedWithItsOwnWrapper(t *testing.T) {
	cfg := config.Defaults()
	cfg.Kobold.WrapperPath, cfg.Llama.WrapperPath, cfg.SDCPP.WrapperPath, cfg.WhisperCPP.WrapperPath = "/kobold", "/llama", "/sd", "/whisper"
	installations := map[string]*backendlaunch.Selection{}
	for _, kind := range backendkind.All() {
		installations[kind.ID] = backendlaunch.NewSelection(kind.DisplayName)
		installations[kind.ID].Select(backendlaunch.Installation{BinaryPath: kind.ExecutableName})
	}
	profiles := launchProfiles{startSettings: func() config.Config { return cfg }, installations: installations}
	kobold, err := profiles.kobold().CurrentLaunchProfile()
	if err != nil || kobold.WrapperPath != "/kobold" {
		t.Errorf("KoboldCpp = %+v (%v)", kobold, err)
	}
	for backendID, test := range map[string]struct {
		section func(config.Config) config.NativeServerConfig
		want    string
	}{
		backendkind.LlamaServer:   {func(cfg config.Config) config.NativeServerConfig { return cfg.Llama }, "/llama"},
		backendkind.SDServer:      {func(cfg config.Config) config.NativeServerConfig { return cfg.SDCPP }, "/sd"},
		backendkind.WhisperServer: {func(cfg config.Config) config.NativeServerConfig { return cfg.WhisperCPP }, "/whisper"},
	} {
		if profile, err := profiles.native(backendID, test.section).CurrentLaunchProfile(); err != nil || profile.WrapperPath != test.want {
			t.Errorf("%s = %+v (%v)", backendID, profile, err)
		}
	}
}

func TestAWrapperIsChangedOnlyByAnAdminAndShown(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN})
	admin := node.as(t, testAdminToken)
	admin.enable()
	wrapper := writeWrapperFile(t, "wrapper")
	request := func(path string) string { return `{"values":{"llama.wrapper_path":` + strconv.Quote(path) + `}}` }

	node.as(t, "").call(http.MethodPost, "/settings", request(wrapper)).expect(t, http.StatusForbidden, "admin_token_required")
	admin.call(http.MethodPost, "/settings", request(wrapper+".missing.exe")).expect(t, http.StatusBadRequest, "invalid_request_error")
	if shown := admin.llama().WrapperPath; shown != "" {
		t.Fatalf("wrapper = %q after refused changes", shown)
	}
	decodeAnswer[siteapi.BackendSettingsResponse](t, admin.call(http.MethodPost, "/settings", request(wrapper)), http.StatusOK)
	if shown := admin.llama().WrapperPath; shown != wrapper {
		t.Fatalf("wrapper = %q, want %q", shown, wrapper)
	}
	for _, backend := range admin.view().Backends {
		if backend.ID != backendkind.LlamaServer && backend.WrapperPath != "" {
			t.Errorf("%s shows the wrapper %q", backend.ID, backend.WrapperPath)
		}
	}
}
