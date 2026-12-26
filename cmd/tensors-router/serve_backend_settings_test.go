package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendsettings"
	"tensors-router/internal/config"
	"tensors-router/internal/kobold"
	"tensors-router/internal/native"
	"tensors-router/internal/proxy"
	"tensors-router/internal/routerstore/routerstoretest"
)

type serveSite struct {
	directory  string
	configPath string
	address    string
}

func newServeSite(t *testing.T, backendSections string) serveSite {
	t.Helper()
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "kcpps"), 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	site := serveSite{directory: directory, configPath: filepath.Join(directory, "config.yaml"), address: listener.Addr().String()}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	site.writeConfig(t, backendSections)
	return site
}

func (site serveSite) writeConfig(t *testing.T, backendSections string) {
	t.Helper()
	root := filepath.ToSlash(site.directory)
	content := fmt.Sprintf(`security:
  profile: "trusted_lan"
server:
  bind: %q
models:
  config_dir: %q
downloader:
  enabled: false
vllm:
  data_dir: %q
cluster:
  store_dir: %q
`, site.address, root+"/kcpps", root+"/vllm", root+"/store") + backendSections
	if err := os.WriteFile(site.configPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (site serveSite) databasePath() string {
	return filepath.Join(site.directory, "store", "analytics.sqlite")
}

func (site serveSite) enableManagement(t *testing.T, file config.Config, values backendsettings.Values) {
	t.Helper()
	ctx := context.Background()
	handle := routerstoretest.OpenAt(t, site.databasePath(), backendsettings.SchemaModule{})
	settings, err := backendsettings.Open(ctx, backendsettings.NewStore(handle.DB(), handle.Reader()), file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Enable(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Change(ctx, values); err != nil {
		t.Fatal(err)
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
}

func (site serveSite) portableDefaults() config.Config {
	cfg := config.Defaults()
	cfg.Server.Bind = site.address
	cfg.Backend.ManagementDir = filepath.Join(site.directory, "store", "backends")
	cfg.Models.ConfigDir = filepath.Join(site.directory, "kcpps")
	cfg.Kobold.DataDir = filepath.Join(site.directory, "kobold")
	cfg.Kobold.BackendURL = "http://127.0.0.1:0"
	cfg.Llama.BackendURL = "http://127.0.0.1:0"
	cfg.SDCPP.BackendURL = "http://127.0.0.1:0"
	cfg.WhisperCPP.BackendURL = "http://127.0.0.1:0"
	return cfg
}

func (site serveSite) openRuntime(t *testing.T) *serveRuntime {
	t.Helper()
	arguments, cfg, err := loadServeConfig([]string{"-config", site.configPath})
	if err != nil {
		t.Fatal(err)
	}
	discard := log.New(io.Discard, "", 0)
	runtime := &serveRuntime{cfg: cfg, arguments: arguments, startupLogger: discard, logger: discard}
	t.Cleanup(runtime.closeLogged)
	if err := runtime.stores.open(context.Background(), cfg, discard); err != nil {
		t.Fatal(err)
	}
	if err := runtime.applyBackendSettings(context.Background()); err != nil {
		t.Fatal(err)
	}
	return runtime
}

const brokenKoboldSection = `backend:
  mode: "llama_sdcpp"
kobold:
  backend_url: "http://0.0.0.0:1"
  embeddings_backend_url: "broken"
  binary_path: ""
  data_dir: ""
  multiuser: 0
  extra_args: ["--host=0.0.0.0"]
`

func TestServeStartsFromTheDatabaseWithABrokenConfigFile(t *testing.T) {
	site := newServeSite(t, brokenKoboldSection)
	if err := runServe([]string{"-config", site.configPath}); err == nil || !strings.Contains(err.Error(), "kobold.backend_url") {
		t.Fatalf("config mode accepted a broken kobold section: %v", err)
	}
	site.enableManagement(t, site.portableDefaults(), backendsettings.Values{"backend.mode": "vllm"})

	served := make(chan error, 1)
	go func() { served <- runServe([]string{"-config", site.configPath}) }()
	client := &http.Client{Timeout: 5 * time.Second}
	waitUntilReachable(t, client, "http://"+site.address+"/ping", served)
	response, err := client.Post("http://"+site.address+"/router/v1/shutdown", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("serve ended with %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatalf("router did not stop; shutdown answered %s", response.Status)
	}
}

func waitUntilReachable(t *testing.T, client *http.Client, address string, served <-chan error) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-served:
			t.Fatalf("serve ended before it was reachable: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
		if response, err := client.Get(address); err == nil {
			_ = response.Body.Close()
			return
		}
	}
	t.Fatal("router never became reachable")
}

func TestServeStopsOnStoredValuesThatCollideAndReleasesTheDatabase(t *testing.T) {
	site := newServeSite(t, "")
	site.enableManagement(t, site.portableDefaults(), backendsettings.Values{"sdcpp.backend_url": "http://127.0.0.1:47860"})
	site.address = "127.0.0.1:47860"
	site.writeConfig(t, "")

	err := runServe([]string{"-config", site.configPath})
	if err == nil {
		t.Fatal("router started although a stored address collides with server.bind")
	}
	for _, want := range []string{"server.bind", "sdcpp.backend_url", "force_disable_backend_management"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
	expectDatabaseReleased(t, site)
}

func expectDatabaseReleased(t *testing.T, site serveSite) {
	t.Helper()
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(site.databasePath() + suffix); !os.IsNotExist(err) {
			t.Errorf("router database is still open: %s exists", suffix)
		}
	}
}

const unreachableUpdateSource = `updates:
  enabled: true
  binary_url: "https://127.0.0.1:1/koboldcpp"
  binary_sha256: "0000000000000000000000000000000000000000000000000000000000000001"
`

func TestAutomaticUpdateRunsOnlyWithBackendsFromTheConfigFile(t *testing.T) {
	site := newServeSite(t, unreachableUpdateSource)
	if err := runServe([]string{"-config", site.configPath}); err == nil || !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Fatalf("config mode did not run the updater: %v", err)
	}
	expectDatabaseReleased(t, site)

	site.enableManagement(t, site.portableDefaults(), nil)
	if err := site.openRuntime(t).updateBackendsOfConfigFile(context.Background()); err != nil {
		t.Fatalf("database mode ran the updater: %v", err)
	}
}

func TestStoredSettingsReachAllFourBackends(t *testing.T) {
	site := newServeSite(t, "")
	stored := backendsettings.Values{}
	for port, section := range []string{"kobold", "llama", "sdcpp", "whispercpp"} {
		stored[section+".backend_url"] = fmt.Sprintf("http://127.0.0.1:%d", 47001+port)
		stored[section+".extra_args"] = fmt.Sprintf(`["--from-database","%s"]`, section)
	}
	site.enableManagement(t, site.portableDefaults(), stored)
	runtime := site.openRuntime(t)
	model := `{"backend_mode":"llama_sdcpp","model_param":"text.gguf","sdmodel":"image.safetensors","whispermodel":"speech.bin"}`
	if err := os.WriteFile(filepath.Join(site.directory, "kcpps", "all.kcpps"), []byte(model), 0o600); err != nil {
		t.Fatal(err)
	}

	families, _, err := createBackends(runtime.cfg, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	split := families[proxy.BackendModeLlamaSDCPP]
	expectStoredLaunch(t, "kobold", 47001, families[proxy.BackendModeKobold].TextBackend.(*kobold.Manager).LaunchArguments())
	for section, launch := range map[string]struct {
		port    int
		backend proxy.Backend
	}{
		"llama":      {47002, split.TextBackend},
		"sdcpp":      {47003, split.ImageBackend},
		"whispercpp": {47004, split.TranscriptionBackend},
	} {
		arguments, err := launch.backend.(*native.Manager).LaunchArguments("all.kcpps")
		if err != nil {
			t.Fatalf("%s: %v", section, err)
		}
		expectStoredLaunch(t, section, launch.port, arguments)
	}
}

func expectStoredLaunch(t *testing.T, section string, port int, arguments []string) {
	t.Helper()
	for _, want := range []string{fmt.Sprint(port), "--from-database", section} {
		if !slices.Contains(arguments, want) {
			t.Errorf("%s arguments %v lack %s", section, arguments, want)
		}
	}
}

func TestShippedConfigsKeepTheirMeaningWithoutManagement(t *testing.T) {
	for _, path := range []string{"config.example.yaml", "deploy/config/node.yaml", "deploy/config/router-managed.yaml"} {
		t.Run(path, func(t *testing.T) {
			path := filepath.Join("..", "..", filepath.FromSlash(path))
			want, err := config.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			_, loaded, err := loadServeConfig([]string{"-config", path})
			if err != nil {
				t.Fatal(err)
			}
			handle := routerstoretest.Open(t, backendsettings.SchemaModule{})
			settings, err := backendsettings.Open(context.Background(), backendsettings.NewStore(handle.DB(), handle.Reader()), loaded)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(settings.Effective(), want) {
				t.Fatalf("effective configuration = %#v\nwant %#v", settings.Effective(), want)
			}
		})
	}
}
