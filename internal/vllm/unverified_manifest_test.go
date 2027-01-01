package vllm

import (
	"slices"
	"strings"
	"testing"
)

func TestServeArgumentsPreferRunnerOverRemovedTaskFlag(t *testing.T) {
	base := VLLMModelConfig{
		Snapshot: SnapshotIdentity{Path: "/models/model", TreeDigest: strings.Repeat("a", 64)},
		Task:     "embed",
		Runner:   "pooling",
	}
	arguments, err := BuildServeArguments(base, "/tmp/vllm.sock")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(arguments, " ")
	if strings.Contains(joined, "--task") {
		t.Fatalf("runner-based config must not emit the removed --task flag: %s", joined)
	}
	if !strings.Contains(joined, "--runner pooling") {
		t.Fatalf("expected --runner to select the pooling runtime: %s", joined)
	}

	legacy := base
	legacy.Runner = ""
	legacyArguments, err := BuildServeArguments(legacy, "/tmp/vllm.sock")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(legacyArguments, " "), "--task embed") {
		t.Fatalf("a config with only a task must still emit --task: %v", legacyArguments)
	}
}

func TestOCIArgumentsOnlyDropHostIdentityWhenOptedIn(t *testing.T) {
	profile := Profile{OCIImage: "sha256:" + strings.Repeat("b", 64), Devices: []string{"rocm"}}
	defaulted := ociCommandArguments("docker", profile, nil, nil, []string{"-c", "pass"}, false)
	optedIn := ociCommandArguments("docker", profile, nil, nil, []string{"-c", "pass"}, false, true)

	// Identity arguments are platform-specific (empty on Windows) and include bare
	// values such as a numeric group id, so compare argument slices rather than
	// searching the joined string, where "4" also matches "--shm-size=4g".
	identity := containerIdentityArguments("docker")
	if len(defaulted)-len(optedIn) != len(identity) {
		t.Fatalf("opting in should remove exactly the %d identity arguments: %v vs %v", len(identity), defaulted, optedIn)
	}
	expected := make([]string, 0, len(optedIn))
	for index := 0; index < len(defaulted); index++ {
		if len(identity) > 0 && index+len(identity) <= len(defaulted) && slices.Equal(defaulted[index:index+len(identity)], identity) {
			index += len(identity) - 1
			continue
		}
		expected = append(expected, defaulted[index])
	}
	if !slices.Equal(expected, optedIn) {
		t.Fatalf("opting in must differ from the default only by the identity arguments:\n want %v\n got  %v", expected, optedIn)
	}
	for _, guarantee := range []string{"--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--device=/dev/kfd"} {
		if !slices.Contains(optedIn, guarantee) {
			t.Fatalf("opting in must not weaken %q: %v", guarantee, optedIn)
		}
	}
}
