package kobold

import (
	"slices"
	"testing"
)

func TestKoboldProcessEnvDropsKCPPPassword(t *testing.T) {
	parent := []string{"PATH=/usr/bin", "KCPP_PASSWORD=secret", "kcpp_password=other", "Kcpp_Password", "KCPP_NO_MMAP_PREFETCH=1", "KCPP_PASSWORDS=kept"}

	got := koboldProcessEnv(parent)

	want := []string{"PATH=/usr/bin", "KCPP_NO_MMAP_PREFETCH=1", "KCPP_PASSWORDS=kept"}
	if !slices.Equal(got, want) {
		t.Fatalf("environment = %v, want %v: KoboldCpp guards every generation endpoint when KCPP_PASSWORD is set", got, want)
	}
}

func TestKoboldLaunchCommandOmitsKCPPPassword(t *testing.T) {
	t.Setenv("KCPP_PASSWORD", "secret")
	manager, err := NewManager(ProcessConfig{BackendURL: "http://127.0.0.1:5001", BinaryPath: "koboldcpp", Multiuser: 1})
	if err != nil {
		t.Fatal(err)
	}

	command := manager.launchCommand()

	if command.Env == nil || slices.Contains(command.Env, "KCPP_PASSWORD=secret") {
		t.Fatalf("KoboldCpp command environment must be set without KCPP_PASSWORD, got %v", command.Env)
	}
}
