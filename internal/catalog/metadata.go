package catalog

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"

	"tensors-router/internal/unloadpolicy"
	"tensors-router/internal/vllm"
)

type RuntimeConfig struct {
	BackendMode               string                 `json:"backend_mode"`
	RouterUnloadPolicy        unloadpolicy.Selection `json:"router_unload_policy"`
	Model                     any                    `json:"model"`
	ModelParam                string                 `json:"model_param"`
	NoModel                   bool                   `json:"nomodel"`
	Threads                   int                    `json:"threads"`
	BLASThreads               int                    `json:"blasthreads"`
	BatchSize                 int                    `json:"batchsize"`
	UBatchSize                int                    `json:"ubatchsize"`
	GPULayers                 LenientInt             `json:"gpulayers"`
	SplitMode                 string                 `json:"splitmode"`
	TensorSplit               any                    `json:"tensor_split"`
	MainGPU                   int                    `json:"maingpu"`
	MainGPUSet                bool                   `json:"-"`
	Device                    string                 `json:"device"`
	UseCUDA                   any                    `json:"usecuda"`
	UseCUBLAS                 any                    `json:"usecublas"`
	UseVulkan                 any                    `json:"usevulkan"`
	UseCPU                    bool                   `json:"usecpu"`
	FlashAttention            *bool                  `json:"flashattention"`
	UseMMap                   bool                   `json:"usemmap"`
	UseMLock                  bool                   `json:"usemlock"`
	LoadMode                  string                 `json:"load_mode"`
	ReasoningPreserve         *LenientBool           `json:"reasoning_preserve"`
	RPCTargets                string                 `json:"rpctargets"`
	DraftModel                string                 `json:"draftmodel"`
	DraftAmount               int                    `json:"draftamount"`
	DraftGPULayers            LenientInt             `json:"draftgpulayers"`
	DraftDFlash               bool                   `json:"draft_dflash"`
	DraftDSpark               bool                   `json:"draft_dspark"`
	QuantKV                   string                 `json:"quantkv"`
	CacheTypeK                string                 `json:"cache_type_k"`
	CacheTypeV                string                 `json:"cache_type_v"`
	Parallel                  int                    `json:"parallel"`
	ContBatching              *bool                  `json:"cont_batching"`
	CacheRAM                  int                    `json:"cache_ram"`
	CtxCheckpoints            int                    `json:"ctx_checkpoints"`
	KVUnified                 *bool                  `json:"kv_unified"`
	CacheIdleSlots            *bool                  `json:"cache_idle_slots"`
	SWAFull                   bool                   `json:"swa_full"`
	SpecType                  string                 `json:"spec_type"`
	SpecDraftTypeK            string                 `json:"spec_draft_type_k"`
	SpecDraftTypeV            string                 `json:"spec_draft_type_v"`
	SpecDraftPMin             float64                `json:"spec_draft_p_min"`
	SpecDraftNUBatch          int                    `json:"spec_draft_n_ubatch"`
	SpecDraftSampling         string                 `json:"spec_draft_sampling"`
	MoECacheMiB               int                    `json:"moe_cache_mib"`
	MoECacheCPUShare          float64                `json:"moe_cache_cpu_share"`
	Shard                     any                    `json:"shard"`
	MediaAllowPrivateURLs     bool                   `json:"media_allow_private_urls"`
	APIKeyFile                string                 `json:"api_key_file"`
	LogPromptsDir             string                 `json:"log_prompts_dir"`
	MMProjDevice              string                 `json:"mmproj_device"`
	ReasoningEffort           string                 `json:"reasoning_effort"`
	ToolsRuntime              string                 `json:"tools_runtime"`
	Agent                     bool                   `json:"agent"`
	UIAgent                   bool                   `json:"ui_agent"`
	NoOpOffload               bool                   `json:"no_op_offload"`
	Realtime                  bool                   `json:"realtime"`
	DecisionType              string                 `json:"decision_type"`
	AgentLoad                 string                 `json:"agentload"`
	ModelsDir                 string                 `json:"models_dir"`
	ModelsPreset              string                 `json:"models_preset"`
	ModelsMax                 int                    `json:"models_max"`
	ModelsAutoload            *bool                  `json:"models_autoload"`
	SSEPingInterval           int                    `json:"sse_ping_interval"`
	AutoFit                   bool                   `json:"autofit"`
	OverrideKV                any                    `json:"overridekv"`
	OverrideTensors           string                 `json:"overridetensors"`
	LoRA                      any                    `json:"lora"`
	Jinja                     bool                   `json:"jinja"`
	Pooling                   string                 `json:"pooling"`
	NCPUFFN                   int                    `json:"n_cpu_ffn"`
	LazyMode                  string                 `json:"lazy_mode"`
	KVUnifiedPerSlot          int                    `json:"kv_unified_per_slot"`
	VideoFPS                  float64                `json:"video_fps"`
	VideoTimestampInterval    int                    `json:"video_timestamp_interval"`
	SDModel                   string                 `json:"sdmodel"`
	SDDiffusionModel          string                 `json:"sddiffusionmodel"`
	SDHighNoiseDiffusionModel string                 `json:"sdhighnoisediffusionmodel"`
	SDUncondDiffusionModel    string                 `json:"sdunconddiffusionmodel"`
	SDLLM                     string                 `json:"sdllm"`
	SDLLMVision               string                 `json:"sdllmvision"`
	SDClipVision              string                 `json:"sdclipvision"`
	SDIPAdapter               string                 `json:"sdipadapter"`
	SDMotionModule            string                 `json:"sdmotionmodule"`
	SDEmbeddingsConnectors    any                    `json:"sdembeddingsconnectors"`
	SDControlNet              string                 `json:"sdcontrolnet"`
	SDPulidWeights            string                 `json:"sdpulidweights"`
	SDPulidIDEmbedding        string                 `json:"sdpulididembedding"`
	SDPulidIDWeight           float64                `json:"sdpulididweight"`
	SDBackend                 string                 `json:"sdbackend"`
	SDParamsBackend           string                 `json:"sdparamsbackend"`
	SDRPCServers              any                    `json:"sdrpcservers"`
	SDMaxVRAM                 any                    `json:"sdmaxvram"`
	SDMaxRAM                  any                    `json:"sdmaxram"`
	SDLinearType              string                 `json:"sdlineartype"`
	SDWeightResidencyTTL      *int                   `json:"sdweightresidencyttl"`
	SDEagerLoad               *bool                  `json:"sdeagerload"`
	SDAutoFit                 *bool                  `json:"sdautofit"`
	SDConditioningCacheSize   *int                   `json:"sdconditioningcachesize"`
	SDMaxPendingJobs          *int                   `json:"sdmaxpendingjobs"`
	SDCompletedTTLSeconds     *int                   `json:"sdcompletedttlseconds"`
	SDBatchedCFG              *bool                  `json:"sdbatchedcfg"`
	SDFlashAttentionMode      string                 `json:"sdflashattentionmode"`
	SDConvDirectMode          string                 `json:"sdconvdirectmode"`
	SDDisablePrefetch         bool                   `json:"sddisableprefetch"`
	SDDisableSegmentedCompute bool                   `json:"sddisablesegmentedcompute"`
	SDSageAttention           bool                   `json:"sdsageattention"`
	SDLinearScale             float64                `json:"sdlinearscale"`
	SDAttnScale               float64                `json:"sdattnscale"`
	SDLogLevel                string                 `json:"sdloglevel"`
	SDImagePreprocess         any                    `json:"sdimagepreprocess"`
	SDModelArgs               string                 `json:"sdmodelargs"`
	SDExtraSampleArgs         string                 `json:"sdextrasampleargs"`
	SDExtraTilingArgs         string                 `json:"sdextratilingargs"`
	SDSplitMode               string                 `json:"sdsplitmode"`
	SDCircular                bool                   `json:"sdcircular"`
	SDCircularX               bool                   `json:"sdcircularx"`
	SDCircularY               bool                   `json:"sdcirculary"`
	SDTensorTypeRules         any                    `json:"sdtensortyperules"`
	SDVAEFormat               string                 `json:"sdvaeformat"`
	SDLoRAModelDir            string                 `json:"sdloramodeldir"`
	SDHiresUpscalersDir       string                 `json:"sdhiresupscalersdir"`
	SDDiffusionFlashAttention bool                   `json:"sddiffusionflashattention"`
	SDDiffusionConvDirect     bool                   `json:"sddiffusionconvdirect"`
	SDVAEConvDirect           bool                   `json:"sdvaeconvdirect"`
	SDUpscaler                string                 `json:"sdupscaler"`
	SDVAE                     string                 `json:"sdvae"`
	SDVAEAuto                 bool                   `json:"sdvaeauto"`
	SDAudioVAE                string                 `json:"sdaudiovae"`
	SDAudioEncoder            string                 `json:"sdaudioencoder"`
	SDTokenizer               string                 `json:"sdtokenizer"`
	SDPhotoMaker              string                 `json:"sdphotomaker"`
	SDT5XXL                   string                 `json:"sdt5xxl"`
	SDClip1                   string                 `json:"sdclip1"`
	SDClip2                   string                 `json:"sdclip2"`
	SDClipL                   string                 `json:"sdclipl"`
	SDClipG                   string                 `json:"sdclipg"`
	SDLoRA                    any                    `json:"sdlora"`
	SDQuant                   int                    `json:"sdquant"`
	SDTiledVAE                int                    `json:"sdtiledvae"`
	SDFlashAttention          bool                   `json:"sdflashattention"`
	SDOffloadCPU              bool                   `json:"sdoffloadcpu"`
	SDVAECPU                  bool                   `json:"sdvaecpu"`
	SDClipGPU                 bool                   `json:"sdclipgpu"`
	SDThreads                 int                    `json:"sdthreads"`
	SDSamplingMethod          string                 `json:"sampling_method"`
	SDHighNoiseSamplingMethod string                 `json:"high_noise_sampling_method"`
	SDScheduler               string                 `json:"scheduler"`
	SDType                    string                 `json:"type"`
	SDRNG                     string                 `json:"rng"`
	SDSamplerRNG              string                 `json:"sampler_rng"`
	SDPrediction              string                 `json:"prediction"`
	SDLoRAApplyMode           string                 `json:"lora_apply_mode"`
	SDCacheMode               string                 `json:"cache_mode"`
	SDCacheOption             string                 `json:"cache_option"`
	ContextSize               int                    `json:"contextsize"`
	EmbeddingsModel           string                 `json:"embeddingsmodel"`
	EmbeddingsMaxCtx          int                    `json:"embeddingsmaxctx"`
	EmbeddingsGPU             bool                   `json:"embeddingsgpu"`
	RunEmbedSeparate          bool                   `json:"run_embed_separate"`
	RouterRunSeparate         bool                   `json:"router_run_separate"`
	MMProj                    any                    `json:"mmproj"`
	MMProjCPU                 bool                   `json:"mmprojcpu"`
	MMProjAuto                *bool                  `json:"mmproj_auto"`
	VisionMaxRes              int                    `json:"visionmaxres"`
	VisionMinTokens           int                    `json:"visionmintokens"`
	VisionMaxTokens           int                    `json:"visionmaxtokens"`
	WhisperModel              string                 `json:"whispermodel"`
	TranscribeModel           string                 `json:"transcribemodel"`
	TranscribeAligner         string                 `json:"transcribealigner"`
	TTSModel                  string                 `json:"ttsmodel"`
	TTSWAVTokenizer           string                 `json:"ttswavtokenizer"`
	TalkerModel               string                 `json:"talkermodel"`
	Code2WAVModel             string                 `json:"code2wavmodel"`
	TTSDir                    string                 `json:"ttsdir"`
	TTSGPU                    bool                   `json:"ttsgpu"`
	TTSMaxLen                 int                    `json:"ttsmaxlen"`
	TTSThreads                int                    `json:"ttsthreads"`
	MusicLLM                  string                 `json:"musicllm"`
	MusicEmbeddings           string                 `json:"musicembeddings"`
	MusicDiffusion            string                 `json:"musicdiffusion"`
	MusicVAE                  string                 `json:"musicvae"`
	MusicLowVRAM              bool                   `json:"musiclowvram"`
	MCPEnabled                bool                   `json:"mcp_enabled"`
	WhisperCPPVADModel        string                 `json:"whispercpp_vad_model"`
	WhisperCPPOptions         map[string]any         `json:"-"`
	VLLM                      VLLMRuntimeConfig      `json:"vllm"`

	RouterJinjaKwargsPrecedence string `json:"router_jinja_kwargs_precedence"`
}

type VLLMRuntimeConfig = vllm.VLLMModelConfig

type configMetadata = RuntimeConfig

type Capabilities struct {
	LLM        bool                  `json:"llm"`
	MCP        bool                  `json:"mcp,omitempty"`
	Image      *ImageCapabilities    `json:"image,omitempty"`
	Embeddings *EmbeddingCapability  `json:"embeddings,omitempty"`
	Multimodal *MultimodalCapability `json:"multimodal,omitempty"`
	Voice      *VoiceCapabilities    `json:"voice,omitempty"`
	Music      *MusicCapabilities    `json:"music,omitempty"`
	Decisions  *DecisionCapability   `json:"decisions,omitempty"`
	Context    int                   `json:"context,omitempty"`
}

type ImageCapabilities struct {
	Model          string   `json:"model,omitempty"`
	Upscaler       string   `json:"upscaler,omitempty"`
	VAE            string   `json:"vae,omitempty"`
	AudioVAE       string   `json:"audio_vae,omitempty"`
	AudioEncoder   string   `json:"audio_encoder,omitempty"`
	VAEAuto        bool     `json:"vae_auto,omitempty"`
	T5XXL          string   `json:"t5xxl,omitempty"`
	Clip1          string   `json:"clip1,omitempty"`
	Clip2          string   `json:"clip2,omitempty"`
	ClipL          string   `json:"clip_l,omitempty"`
	ClipG          string   `json:"clip_g,omitempty"`
	LoRA           []string `json:"lora,omitempty"`
	Quant          int      `json:"quant,omitempty"`
	TiledVAE       int      `json:"tiled_vae,omitempty"`
	FlashAttention bool     `json:"flash_attention,omitempty"`
	OffloadCPU     bool     `json:"offload_cpu,omitempty"`
	VAECPU         bool     `json:"vae_cpu,omitempty"`
	ClipGPU        bool     `json:"clip_gpu,omitempty"`
}

type EmbeddingCapability struct {
	Model    string `json:"model,omitempty"`
	MaxCtx   int    `json:"max_ctx,omitempty"`
	GPU      bool   `json:"gpu,omitempty"`
	Separate bool   `json:"separate"`
}

type MultimodalCapability struct {
	Projector    string `json:"projector,omitempty"`
	VisionMaxRes int    `json:"vision_max_res,omitempty"`
	MinTokens    int    `json:"min_tokens,omitempty"`
	MaxTokens    int    `json:"max_tokens,omitempty"`
}

type VoiceCapabilities struct {
	WhisperModel      string `json:"whisper_model,omitempty"`
	TranscribeAligner string `json:"transcribe_aligner,omitempty"`
	VADModel          string `json:"vad_model,omitempty"`
	TTSModel          string `json:"tts_model,omitempty"`
	WAVTokenizer      string `json:"wav_tokenizer,omitempty"`
	TalkerModel       string `json:"talker_model,omitempty"`
	Code2WAVModel     string `json:"code2wav_model,omitempty"`
	Directory         string `json:"directory,omitempty"`
	GPU               bool   `json:"gpu,omitempty"`
	MaxLen            int    `json:"max_len,omitempty"`
	Threads           int    `json:"threads,omitempty"`
	Realtime          bool   `json:"realtime,omitempty"`
}

type MusicCapabilities struct {
	LLM        string `json:"llm,omitempty"`
	Embeddings string `json:"embeddings,omitempty"`
	Diffusion  string `json:"diffusion,omitempty"`
	VAE        string `json:"vae,omitempty"`
	LowVRAM    bool   `json:"low_vram,omitempty"`
}

func LoadRuntimeConfig(path string) (RuntimeConfig, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return RuntimeConfig{}, err
	}
	return DecodeRuntimeConfig(content)
}

func DecodeRuntimeConfig(content []byte) (RuntimeConfig, error) {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(content, &values); err != nil {
		return RuntimeConfig{}, err
	}
	for key, value := range values {
		if strings.HasPrefix(key, "llama_") {
			values[strings.TrimPrefix(key, "llama_")] = value
		}
	}
	normalized, err := json.Marshal(values)
	if err != nil {
		return RuntimeConfig{}, err
	}
	var metadata RuntimeConfig
	if err := json.Unmarshal(normalized, &metadata); err != nil {
		return RuntimeConfig{}, err
	}
	if raw, ok := values["maingpu"]; ok && strings.TrimSpace(string(raw)) != "null" {
		metadata.MainGPUSet = true
	}
	metadata.WhisperCPPOptions = make(map[string]any)
	for key, raw := range values {
		if !strings.HasPrefix(key, "whispercpp_") {
			continue
		}
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			return RuntimeConfig{}, err
		}
		metadata.WhisperCPPOptions[key] = value
	}
	return metadata, nil
}

func (metadata RuntimeConfig) TextModelPath() string {
	if strings.TrimSpace(metadata.ModelParam) != "" {
		return strings.TrimSpace(metadata.ModelParam)
	}
	if value := firstStringValue(metadata.Model); value != "" {
		return value
	}
	if strings.TrimSpace(metadata.TalkerModel) != "" {
		return strings.TrimSpace(metadata.TalkerModel)
	}
	if strings.TrimSpace(metadata.TTSModel) != "" {
		return strings.TrimSpace(metadata.TTSModel)
	}
	if metadata.RunsSeparate() {
		return ""
	}
	return strings.TrimSpace(metadata.EmbeddingsModel)
}

func (metadata RuntimeConfig) ExplicitTextModelPath() string {
	if strings.TrimSpace(metadata.ModelParam) != "" {
		return strings.TrimSpace(metadata.ModelParam)
	}
	if value := firstStringValue(metadata.Model); value != "" {
		return value
	}
	if metadata.RunsSeparate() {
		return ""
	}
	return strings.TrimSpace(metadata.EmbeddingsModel)
}

func (metadata RuntimeConfig) ImageModelPath() string {
	if strings.TrimSpace(metadata.SDModel) != "" {
		return strings.TrimSpace(metadata.SDModel)
	}
	return strings.TrimSpace(metadata.SDDiffusionModel)
}

func (metadata RuntimeConfig) MMProjPath() string {
	return firstStringValue(metadata.MMProj)
}

func (metadata RuntimeConfig) StandaloneTextToSpeech() bool {
	return metadata.ExplicitTextModelPath() == "" && strings.TrimSpace(metadata.TTSModel) != ""
}

func LlamaServesTextToSpeech(voice *VoiceCapabilities) bool {
	return voice != nil && strings.TrimSpace(voice.TTSModel) != "" && strings.TrimSpace(voice.WAVTokenizer) != ""
}

func (metadata RuntimeConfig) TensorSplitValue() string {
	values := runtimeStringValues(metadata.TensorSplit)
	if len(values) == 0 {
		return ""
	}
	return strings.Join(values, ",")
}

func contextWindowFrom(metadata configMetadata) int {
	if metadata.ContextSize > 0 {
		return metadata.ContextSize
	}
	return metadata.VLLM.Settings.MaxModelLength
}

func capabilitiesFromMetadata(metadata configMetadata, hasLLM bool, hasImage bool, hasEmbeddings bool, hasMultimodal bool, hasVoice bool, hasMusic bool) Capabilities {
	capabilities := Capabilities{
		LLM:     hasLLM,
		MCP:     metadata.MCPEnabled,
		Context: contextWindowFrom(metadata),
	}
	if hasImage {
		capabilities.Image = &ImageCapabilities{
			Model:          metadata.ImageModelPath(),
			Upscaler:       strings.TrimSpace(metadata.SDUpscaler),
			VAE:            strings.TrimSpace(metadata.SDVAE),
			AudioVAE:       strings.TrimSpace(metadata.SDAudioVAE),
			AudioEncoder:   strings.TrimSpace(metadata.SDAudioEncoder),
			VAEAuto:        metadata.SDVAEAuto,
			T5XXL:          strings.TrimSpace(metadata.SDT5XXL),
			Clip1:          strings.TrimSpace(metadata.SDClip1),
			Clip2:          strings.TrimSpace(metadata.SDClip2),
			ClipL:          strings.TrimSpace(metadata.SDClipL),
			ClipG:          strings.TrimSpace(metadata.SDClipG),
			LoRA:           stringValues(metadata.SDLoRA),
			Quant:          metadata.SDQuant,
			TiledVAE:       metadata.SDTiledVAE,
			FlashAttention: metadata.SDFlashAttention,
			OffloadCPU:     metadata.SDOffloadCPU,
			VAECPU:         metadata.SDVAECPU,
			ClipGPU:        metadata.SDClipGPU,
		}
	}
	if hasEmbeddings {
		capabilities.Embeddings = &EmbeddingCapability{
			Model:    strings.TrimSpace(metadata.EmbeddingsModel),
			MaxCtx:   metadata.EmbeddingsMaxCtx,
			GPU:      metadata.EmbeddingsGPU,
			Separate: metadata.RunsSeparate(),
		}
	}
	if hasMultimodal {
		capabilities.Multimodal = &MultimodalCapability{
			Projector:    firstStringValue(metadata.MMProj),
			VisionMaxRes: metadata.VisionMaxRes,
			MinTokens:    metadata.VisionMinTokens,
			MaxTokens:    metadata.VisionMaxTokens,
		}
	}
	if hasVoice {
		capabilities.Voice = &VoiceCapabilities{
			WhisperModel:      metadata.TranscriptionModelPath(),
			TranscribeAligner: strings.TrimSpace(metadata.TranscribeAligner),
			VADModel:          strings.TrimSpace(metadata.WhisperCPPVADModel),
			TTSModel:          strings.TrimSpace(metadata.TTSModel),
			WAVTokenizer:      strings.TrimSpace(metadata.TTSWAVTokenizer),
			TalkerModel:       strings.TrimSpace(metadata.TalkerModel),
			Code2WAVModel:     strings.TrimSpace(metadata.Code2WAVModel),
			Directory:         strings.TrimSpace(metadata.TTSDir),
			GPU:               metadata.TTSGPU,
			MaxLen:            metadata.TTSMaxLen,
			Threads:           metadata.TTSThreads,
		}
	}
	if metadata.Realtime {
		capabilities.Voice = withRealtimeSessions(capabilities.Voice)
	}
	if hasMusic {
		capabilities.Music = &MusicCapabilities{
			LLM:        strings.TrimSpace(metadata.MusicLLM),
			Embeddings: strings.TrimSpace(metadata.MusicEmbeddings),
			Diffusion:  strings.TrimSpace(metadata.MusicDiffusion),
			VAE:        strings.TrimSpace(metadata.MusicVAE),
			LowVRAM:    metadata.MusicLowVRAM,
		}
	}
	return capabilities
}

func runtimeStringValues(value any) []string {
	switch typed := value.(type) {
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return nil
		}
		return []string{trimmed}
	case []any:
		values := make([]string, 0, len(typed))
		for _, item := range typed {
			values = append(values, runtimeStringValues(item)...)
		}
		return values
	case float64:
		return []string{strconv.FormatFloat(typed, 'f', -1, 64)}
	case int:
		return []string{strconv.Itoa(typed)}
	default:
		return nil
	}
}
