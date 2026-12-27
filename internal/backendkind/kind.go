package backendkind

import "tensors-router/internal/backendmode"

const (
	KoboldCPP     = "koboldcpp"
	LlamaServer   = "llama-server"
	SDServer      = "sd-server"
	WhisperServer = "whisper-server"
)

type Kind struct {
	ID                    string
	DisplayName           string
	ExecutableName        string
	Mode                  string
	OfficialRepositoryURL string
	FollowsPrereleases    bool
	RollingRelease        string
}

func All() []Kind {
	return []Kind{
		{ID: KoboldCPP, DisplayName: "KoboldCpp", ExecutableName: "koboldcpp", Mode: backendmode.Kobold, OfficialRepositoryURL: "https://github.com/LostRuins/koboldcpp", RollingRelease: "rolling"},
		{ID: LlamaServer, DisplayName: "llama.cpp", ExecutableName: "llama-server", Mode: backendmode.LlamaSDCPP, OfficialRepositoryURL: "https://github.com/ggml-org/llama.cpp", FollowsPrereleases: true},
		{ID: SDServer, DisplayName: "stable-diffusion.cpp", ExecutableName: "sd-server", Mode: backendmode.LlamaSDCPP, OfficialRepositoryURL: "https://github.com/leejet/stable-diffusion.cpp"},
		{ID: WhisperServer, DisplayName: "whisper.cpp", ExecutableName: "whisper-server", Mode: backendmode.LlamaSDCPP, OfficialRepositoryURL: "https://github.com/ggml-org/whisper.cpp", FollowsPrereleases: true},
	}
}

func Lookup(id string) (Kind, bool) {
	for _, kind := range All() {
		if kind.ID == id {
			return kind, true
		}
	}
	return Kind{}, false
}
