package backendsettings

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/config"
	"tensors-router/internal/routerstore/routerstoretest"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	handle := routerstoretest.Open(t, SchemaModule{})
	return NewStore(handle.DB(), handle.Reader())
}

func fileConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Defaults()
	cfg.Backend.ManagementDir = t.TempDir()
	return cfg
}

func openManager(t *testing.T, store *Store, file config.Config) *Manager {
	t.Helper()
	manager, err := Open(context.Background(), store, file)
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

func enabledManager(t *testing.T, store *Store, file config.Config) *Manager {
	t.Helper()
	manager := openManager(t, store, file)
	if _, err := manager.Enable(context.Background()); err != nil {
		t.Fatal(err)
	}
	return manager
}

func storedState(t *testing.T, store *Store) State {
	t.Helper()
	state, err := store.State(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func TestEnablingChangesNothingThatRuns(t *testing.T) {
	file := configWithEverySettingChanged()
	file.Backend.ManagementDir = t.TempDir()
	store := newTestStore(t)
	manager := openManager(t, store, file)
	if decision := manager.Decision(); decision.Source != SourceConfigFile || decision.Reason != ReasonNeverEnabled {
		t.Fatalf("decision before enabling = %+v", decision)
	}
	outcome, err := manager.Enable(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Decision.Source != SourceDatabase || len(outcome.PendingRouterRestart) != 0 {
		t.Fatalf("outcome = %+v", outcome)
	}
	if !reflect.DeepEqual(manager.Effective(), file) {
		t.Fatalf("effective configuration changed\n got %#v\nwant %#v", manager.Effective(), file)
	}
	if reopened := openManager(t, store, file); !reflect.DeepEqual(reopened.Effective(), file) {
		t.Fatal("effective configuration changed after a restart")
	}
}

func TestEnablingAgainKeepsTheStoredValues(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	manager := enabledManager(t, store, fileConfig(t))
	if _, err := manager.Change(ctx, Values{"kobold.multiuser": "5"}); err != nil {
		t.Fatal(err)
	}
	firstImport := storedState(t, store).Switch.FirstImportedAt
	if _, err := manager.Disable(ctx); err != nil {
		t.Fatal(err)
	}
	if decision := manager.Decision(); decision.Source != SourceConfigFile || decision.Reason != ReasonSwitchedOff {
		t.Fatalf("decision after disabling = %+v", decision)
	}
	if got := manager.Effective().Kobold.Multiuser; got != 1 {
		t.Fatalf("multiuser after disabling = %d, want the config.yaml value", got)
	}
	if _, err := manager.Enable(ctx); err != nil {
		t.Fatal(err)
	}
	if got := manager.Effective().Kobold.Multiuser; got != 5 {
		t.Fatalf("multiuser after enabling again = %d, want the stored value", got)
	}
	if got := storedState(t, store).Switch.FirstImportedAt; !got.Equal(firstImport) {
		t.Fatalf("first import moved from %s to %s", firstImport, got)
	}
}

func TestImportAgainReplacesTheStoredValues(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	file := fileConfig(t)
	manager := openManager(t, store, file)
	if _, err := manager.ImportAgain(ctx, file); !errors.Is(err, ErrDisabled) {
		t.Fatalf("import before the first enabling = %v", err)
	}
	if _, err := manager.Enable(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Change(ctx, Values{"kobold.multiuser": "5"}); err != nil {
		t.Fatal(err)
	}
	editedFile := file
	editedFile.Kobold.Multiuser = 9
	if _, err := manager.ImportAgain(ctx, editedFile); err != nil {
		t.Fatal(err)
	}
	if got := manager.Effective().Kobold.Multiuser; got != 9 {
		t.Fatalf("multiuser = %d, want the edited config.yaml value", got)
	}
}

func TestOnlyRouterRestartSettingsArePending(t *testing.T) {
	ctx := context.Background()
	manager := enabledManager(t, newTestStore(t), fileConfig(t))
	outcome, err := manager.Change(ctx, Values{"llama.backend_url": "http://127.0.0.1:6100", "llama.extra_args": `["--parallel","2"]`})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"llama.backend_url"}; !slices.Equal(outcome.PendingRouterRestart, want) {
		t.Fatalf("pending = %v, want %v", outcome.PendingRouterRestart, want)
	}
	outcome, err = manager.Disable(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(outcome.PendingRouterRestart) != 0 {
		t.Fatalf("pending after returning to the running values = %v", outcome.PendingRouterRestart)
	}
}

func TestDisablingListsValuesThatNeedARestart(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	file := fileConfig(t)
	if _, err := enabledManager(t, store, file).Change(ctx, Values{"sdcpp.data_dir": "./other"}); err != nil {
		t.Fatal(err)
	}
	outcome, err := openManager(t, store, file).Disable(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"sdcpp.data_dir"}; !slices.Equal(outcome.PendingRouterRestart, want) {
		t.Fatalf("pending = %v, want %v", outcome.PendingRouterRestart, want)
	}
}

func TestForceSwitchWinsOverAnEnabledDatabase(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	file := fileConfig(t)
	if _, err := enabledManager(t, store, file).Change(ctx, Values{"kobold.multiuser": "5"}); err != nil {
		t.Fatal(err)
	}
	before := storedState(t, store)
	file.Backend.ForceDisableBackendManagement = true
	manager := openManager(t, store, file)
	if decision := manager.Decision(); decision.Source != SourceConfigFile || !decision.Locked() {
		t.Fatalf("decision = %+v", decision)
	}
	if !reflect.DeepEqual(manager.Effective(), file) {
		t.Fatal("effective configuration is not config.yaml")
	}
	for name, change := range map[string]func() (Outcome, error){
		"enable":  func() (Outcome, error) { return manager.Enable(ctx) },
		"disable": func() (Outcome, error) { return manager.Disable(ctx) },
		"import":  func() (Outcome, error) { return manager.ImportAgain(ctx, file) },
		"change":  func() (Outcome, error) { return manager.Change(ctx, Values{"kobold.multiuser": "6"}) },
	} {
		if _, err := change(); !errors.Is(err, ErrLocked) {
			t.Errorf("%s error = %v, want ErrLocked", name, err)
		}
	}
	if after := storedState(t, store); !reflect.DeepEqual(after, before) {
		t.Fatalf("stored state changed from %+v to %+v", before, after)
	}
}

func TestRefusedChangeStoresNothing(t *testing.T) {
	ctx := context.Background()
	for name, test := range map[string]struct {
		values Values
		want   string
	}{
		"two backends on one port":     {Values{"llama.backend_url": "http://localhost:7000", "sdcpp.backend_url": "http://127.0.0.1:7000", "kobold.multiuser": "4"}, "sdcpp.backend_url"},
		"port of the router":           {Values{"kobold.multiuser": "4", "whispercpp.backend_url": "http://127.0.0.1:8080"}, "server.bind"},
		"network address":              {Values{"kobold.multiuser": "4", "kobold.backend_url": "http://0.0.0.0:5001"}, "kobold.backend_url"},
		"server checked in any mode":   {Values{"kobold.multiuser": "4", "llama.data_dir": " "}, "llama.data_dir"},
		"unknown default mode":         {Values{"kobold.multiuser": "4", "backend.mode": "other"}, "backend.mode"},
		"not a number":                 {Values{"kobold.quiet": "false", "kobold.multiuser": "many"}, "kobold.multiuser"},
		"not a list":                   {Values{"kobold.multiuser": "4", "llama.extra_args": "--parallel 2"}, "llama.extra_args"},
		"null in a list":               {Values{"kobold.multiuser": "4", "llama.extra_args": `["--parallel",null]`}, "llama.extra_args"},
		"unknown setting":              {Values{"kobold.multiuser": "4", "kobold.binary_path": "/tmp/program"}, "kobold.binary_path"},
		"value outside the validators": {Values{"kobold.quiet": "false", "kobold.multiuser": "0"}, "kobold.multiuser"},
	} {
		t.Run(name, func(t *testing.T) {
			store := newTestStore(t)
			manager := enabledManager(t, store, fileConfig(t))
			before := storedState(t, store)
			effective := manager.Effective()
			_, err := manager.Change(ctx, test.values)
			var invalid *InvalidSettingsError
			if !errors.As(err, &invalid) || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("change error = %v, want one naming %s", err, test.want)
			}
			if after := storedState(t, store); !reflect.DeepEqual(after, before) {
				t.Fatalf("stored state changed from %+v to %+v", before, after)
			}
			if !reflect.DeepEqual(manager.Effective(), effective) {
				t.Fatal("effective configuration changed")
			}
		})
	}
}

func TestChangeNeedsAnEnabledDatabase(t *testing.T) {
	store := newTestStore(t)
	manager := openManager(t, store, fileConfig(t))
	if _, err := manager.Change(context.Background(), Values{"kobold.multiuser": "4"}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("change error = %v", err)
	}
	if state := storedState(t, store); len(state.Values) != 0 {
		t.Fatalf("stored values = %v", state.Values)
	}
}

func TestRefusedArgumentsAreNotStored(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct{ key, argument string }{
		{"kobold.extra_args", "--host"},
		{"kobold.extra_args", "--host=0.0.0.0"},
		{"kobold.extra_args", "--port=80"},
		{"kobold.extra_args", "--password=example"},
		{"kobold.extra_args", "--hordekey"},
		{"kobold.extra_args", "--adminpassword"},
		{"kobold.extra_args", "--adminp=example"},
		{"llama.extra_args", "--host=0.0.0.0"},
		{"llama.extra_args", "--port"},
		{"llama.extra_args", "--api-key"},
		{"llama.extra_args", "--api_key=example"},
		{"llama.extra_args", "--hf-token"},
		{"llama.extra_args", "https://user:example@models.test/model.gguf"},
		{"sdcpp.extra_args", "--listen-ip=0.0.0.0"},
		{"sdcpp.extra_args", "-l"},
		{"sdcpp.extra_args", "-l=0.0.0.0"},
		{"sdcpp.extra_args", "--listen-port"},
		{"sdcpp.extra_args", "--api-key=example"},
		{"sdcpp.extra_args", "--api-key-file"},
		{"whispercpp.extra_args", "--host=0.0.0.0"},
		{"whispercpp.extra_args", "--public"},
	} {
		t.Run(test.key+" "+test.argument, func(t *testing.T) {
			store := newTestStore(t)
			manager := enabledManager(t, store, fileConfig(t))
			_, err := manager.Change(ctx, Values{test.key: encodeStringList([]string{"--threads", "4", test.argument})})
			section, _, _ := strings.Cut(test.key, ".")
			if err == nil || !strings.Contains(err.Error(), section+".extra_args") {
				t.Fatalf("change error = %v", err)
			}
			if strings.Contains(err.Error(), "example") {
				t.Fatalf("error repeats the secret: %v", err)
			}
			if got := storedState(t, store).Values[test.key]; got != "[]" {
				t.Fatalf("stored %s = %s", test.key, got)
			}
		})
	}
}

func TestArgumentsThatOnlyLookRefusedAreStored(t *testing.T) {
	manager := enabledManager(t, newTestStore(t), fileConfig(t))
	arguments := []string{"--admin", "--api-key-file", "keys.txt", "--model-url", "https://models.test/model.gguf"}
	if _, err := manager.Change(context.Background(), Values{"llama.extra_args": encodeStringList(arguments)}); err != nil {
		t.Fatal(err)
	}
	if got := manager.Effective().Llama.ExtraArgs; !slices.Equal(got, arguments) {
		t.Fatalf("llama arguments = %v", got)
	}
}

func TestEnablingRefusesSecretsFromTheConfigFile(t *testing.T) {
	store := newTestStore(t)
	file := fileConfig(t)
	file.Llama.ExtraArgs = []string{"--hf-token", "example"}
	if _, err := openManager(t, store, file).Enable(context.Background()); err == nil || !strings.Contains(err.Error(), "llama.extra_args") {
		t.Fatalf("enable error = %v", err)
	}
	if state := storedState(t, store); state.Switch.Enabled || len(state.Values) != 0 {
		t.Fatalf("stored state = %+v", state)
	}
}

func TestAFailedEnablingStepLeavesManagementOffAndStoresNothing(t *testing.T) {
	store := newTestStore(t)
	manager := openManager(t, store, fileConfig(t))
	stepFailure := errors.New("binary cannot be recorded")
	_, err := manager.Enable(context.Background(), func(ctx context.Context, transaction *sql.Tx) error {
		if _, err := transaction.ExecContext(ctx, `UPDATE backend_settings SET value = 'half done'`); err != nil {
			return err
		}
		return stepFailure
	})
	if !errors.Is(err, stepFailure) {
		t.Fatalf("got %v, want the failure of the step", err)
	}
	if state := storedState(t, store); state.Switch.Enabled || len(state.Values) != 0 {
		t.Fatalf("stored state = %+v", state)
	}
	if decision := manager.Decision(); decision.Reason != ReasonNeverEnabled {
		t.Fatalf("decision = %+v", decision)
	}
}
