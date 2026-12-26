package backendkind_test

import (
	"testing"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/config"
)

func TestOfficialRepositoriesMatchTheConfigDefaults(t *testing.T) {
	updates := config.Defaults().Updates
	configured := map[string]string{
		backendkind.KoboldCPP:     updates.BinaryRepositoryURL,
		backendkind.LlamaServer:   updates.LlamaRepositoryURL,
		backendkind.SDServer:      updates.SDCPPRepositoryURL,
		backendkind.WhisperServer: updates.WhisperCPPRepositoryURL,
	}
	kinds := backendkind.All()
	if len(kinds) != len(configured) {
		t.Fatalf("%d backend kinds, but config.yaml has a default repository for %d", len(kinds), len(configured))
	}
	for _, kind := range kinds {
		if kind.OfficialRepositoryURL != configured[kind.ID] {
			t.Errorf("%s: official repository %q differs from the config default %q", kind.ID, kind.OfficialRepositoryURL, configured[kind.ID])
		}
	}
}
