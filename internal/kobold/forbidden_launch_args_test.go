package kobold

import "testing"

func TestForbiddenLaunchArgsRejectsRouterOwnedAndWorkerFlags(t *testing.T) {
	for _, argument := range []string{
		"--host", "--port=5001", "--password", "--password=secret",
		"--beavernetkey", "--beavernetkey=abc", "--beaver", "--hordekey", "--hordek=abc", " --pass ",
	} {
		if err := rejectForbiddenLaunchArgs([]string{"--threads", "4", argument}); err == nil {
			t.Fatalf("expected %q to be rejected", argument)
		}
	}
}

func TestForbiddenLaunchArgsAllowsOtherFlags(t *testing.T) {
	allowed := []string{"--hordemaxctx", "512", "--hordemodelname", "x", "--threads=4", "--adminpassword", "--portable", "secret", "--hostname"}
	if err := rejectForbiddenLaunchArgs(allowed); err != nil {
		t.Fatalf("unexpected rejection: %v", err)
	}
}

func TestNewManagerRejectsExternalWorkerExtraArgs(t *testing.T) {
	for _, argument := range []string{"--beavernetkey=abc", "--hordekey", "--password"} {
		if _, err := NewManager(ProcessConfig{BackendURL: "http://127.0.0.1:5001", Multiuser: 1, ExtraArgs: []string{argument, "secret"}}); err == nil {
			t.Fatalf("expected %q in kobold.extra_args to be rejected", argument)
		}
	}
}
