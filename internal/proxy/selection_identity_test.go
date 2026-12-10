package proxy

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

const (
	selectionIdentityLocalNode = "local"
	selectionIdentitySlaveNode = "slave-a"
	selectionIdentitySlaveURL  = "http://slave-a"
)

func standaloneRegistryModelsFromConfigs(t *testing.T, configs map[string]string, backendMode string) []cluster.Model {
	t.Helper()
	dir := t.TempDir()
	for modelID, content := range configs {
		if err := os.WriteFile(filepath.Join(dir, modelID+".kcpps"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	models, err := catalog.New(dir).List()
	if err != nil {
		t.Fatal(err)
	}
	registry := cluster.NewRegistry(cluster.RoleStandalone, selectionIdentityLocalNode, "")
	if err := registry.UpdateLocal(cluster.LocalModelsWithBackendMode(models, selectionIdentityLocalNode, "", cluster.SourceLocal, backendMode)); err != nil {
		t.Fatal(err)
	}
	return registry.Models()
}

func masterRegistryModels(t *testing.T, local []cluster.Model, slave []cluster.Model) []cluster.Model {
	t.Helper()
	registry := cluster.NewRegistry(cluster.RoleMaster, selectionIdentityLocalNode, "http://master")
	if err := registry.UpdateLocal(local); err != nil {
		t.Fatal(err)
	}
	if len(slave) > 0 {
		snapshot := cluster.Snapshot{ProtocolVersion: cluster.ProtocolVersion, NodeID: selectionIdentitySlaveNode, NodeURL: selectionIdentitySlaveURL, Models: slave}
		if err := registry.UpdateNode(snapshot); err != nil {
			t.Fatal(err)
		}
	}
	return registry.Models()
}

func decisionModelWithHashes(publicID string, nodeID string, modelHash string, configHash string) cluster.Model {
	model := clusterDecisionModel(publicID, nodeID, cluster.SourceSlave, "clef")
	model.ModelHash = modelHash
	model.ConfigHash = configHash
	return model
}

func systemOneSelectionCandidates(models []cluster.Model) map[string]selectionCandidate {
	return clusterSelectionCandidates(models, func(model cluster.Model) bool {
		return registryModelSupportsOpenAIPath(model, pathSystemOne)
	}, snapshotFlagLoaded(pathSystemOne))
}

func assertCandidatePublicIDs(t *testing.T, candidates map[string]selectionCandidate, want ...string) {
	t.Helper()
	got := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		got = append(got, candidate.publicID)
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("candidate public IDs = %q, want %q", got, want)
	}
}

func TestSelectionCandidatesKeepIdenticalConfigsApart(t *testing.T) {
	identical := `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf","decision_type":"clef"}`
	models := standaloneRegistryModelsFromConfigs(t, map[string]string{"d1-a": identical, "d1-c": identical}, BackendModeLlamaSDCPP)

	assertCandidatePublicIDs(t, systemOneSelectionCandidates(models), "d1-a", "d1-c")
}

func TestSelectionCandidatesKeepDifferentModelFilesApart(t *testing.T) {
	models := standaloneRegistryModelsFromConfigs(t, map[string]string{
		"clef": `{"backend_mode":"llama_sdcpp","model_param":"clef.gguf","decision_type":"clef"}`,
		"lev":  `{"backend_mode":"llama_sdcpp","model_param":"lev.gguf","decision_type":"clef"}`,
	}, BackendModeLlamaSDCPP)

	assertCandidatePublicIDs(t, systemOneSelectionCandidates(models), "clef", "lev")
}

func TestSelectionCandidatesSplitSameLocalIDWithDifferentModels(t *testing.T) {
	models := masterRegistryModels(t,
		[]cluster.Model{decisionModelWithHashes("d1-a", selectionIdentityLocalNode, "model-one", "shared-config")},
		[]cluster.Model{decisionModelWithHashes("d1-a", selectionIdentitySlaveNode, "model-two", "shared-config")},
	)

	assertCandidatePublicIDs(t, systemOneSelectionCandidates(models), "d1-a", "d1-a-2")
}

func TestSelectionCandidatesFoldReplicas(t *testing.T) {
	idleLocal := decisionModelWithHashes("d1-a", selectionIdentityLocalNode, "model-one", "shared-config")
	loadedSlave := decisionModelWithHashes("d1-a", selectionIdentitySlaveNode, "model-one", "shared-config")
	loadedSlave.Loaded = true
	models := masterRegistryModels(t, []cluster.Model{idleLocal}, []cluster.Model{loadedSlave})

	candidates := systemOneSelectionCandidates(models)

	assertCandidatePublicIDs(t, candidates, "d1-a")
	for _, candidate := range candidates {
		if !candidate.loaded {
			t.Fatal("replica fold dropped the loaded flag of the slave replica")
		}
	}
}

func TestSelectionCandidatesAreCaseSensitive(t *testing.T) {
	models := masterRegistryModels(t, []cluster.Model{
		decisionModelWithHashes("d1-a", selectionIdentityLocalNode, "model-one", "shared-config"),
		decisionModelWithHashes("D1-a", selectionIdentityLocalNode, "model-one", "shared-config"),
	}, nil)

	candidates := systemOneSelectionCandidates(models)

	assertCandidatePublicIDs(t, candidates, "D1-a", "d1-a")
	_, err := chooseSelectorlessModel(candidates, pathSystemOne, decisionSelectionFamily)
	if err == nil || !strings.Contains(err.Error(), "available: D1-a, d1-a") {
		t.Fatalf("err=%v, want ambiguity listing D1-a, d1-a in byte order", err)
	}
}

func TestSelectorlessVLLMClassifyRefusesTwoPoolingConfigsWithEqualSettings(t *testing.T) {
	models := standaloneRegistryModelsFromConfigs(t, map[string]string{
		"pool-a": `{"backend_mode":"vllm","vllm":{"runner":"pooling","task":"classification","snapshot":{"path":"/models/pool-a"}}}`,
		"pool-b": `{"backend_mode":"vllm","vllm":{"runner":"pooling","task":"classification","snapshot":{"path":"/models/pool-b"}}}`,
	}, BackendModeVLLM)

	selected, err := selectClusterVLLMModel(models, pathClassify, snapshotFlagLoaded(pathClassify))

	var routeErr transportRouteError
	if !errors.As(err, &routeErr) || routeErr.status != http.StatusBadRequest || routeErr.code != "ambiguous_model_selector" {
		t.Fatalf("selected=%q err=%v, want 400 ambiguous_model_selector", selected, err)
	}
	if !strings.Contains(routeErr.message, "pool-a, pool-b") {
		t.Fatalf("message %q does not list both pooling configs", routeErr.message)
	}
}
