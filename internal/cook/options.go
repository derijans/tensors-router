package cook

import (
	"encoding/json"
	"sort"
	"strings"

	"tensors-router/internal/backendmode"
	"tensors-router/internal/catalog"
	"tensors-router/internal/idleunload"
	"tensors-router/internal/unloadpolicy"
)

const (
	modelFlag    = "--model"
	loadModeFlag = "--load-mode"
	specTypeFlag = "--spec-type"
)

const (
	LaneCommon     = "common"
	LaneRuntime    = "runtime"
	LaneText       = KindText
	LaneImage      = KindImage
	LaneEmbeddings = KindEmbeddings
	LaneMultimodal = "multimodal"
	LaneVoice      = "voice"
	LaneMusic      = "music"
)

const (
	ValueString     = "string"
	ValueStringList = "string_list"
	ValueNumber     = "number"
	ValueBool       = "bool"
	ValueJSON       = "json"

	jinjaPrecedenceKey = catalog.RouterJinjaKwargsPrecedenceKey
)

const (
	SectionLLM     = "llm"
	SectionImage   = "image"
	SectionEmbed   = "embed"
	SectionVoice   = "voice"
	SectionMusic   = "music"
	SectionRuntime = "runtime"
	SectionOther   = "other"
)

const (
	SourceKoboldCPP             = "https://github.com/LostRuins/koboldcpp/blob/concedo/koboldcpp.py"
	SourceKoboldCPPWiki         = "https://github.com/LostRuins/koboldcpp/wiki"
	SourceLlamaCPPServer        = "https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md"
	SourceWhisperCPPServer      = "https://github.com/ggml-org/whisper.cpp/blob/master/examples/server/README.md"
	SourceStableDiffusionCPP    = "https://github.com/leejet/stable-diffusion.cpp/blob/master/examples/server/README.md"
	SourceStableDiffusionCLICPP = "https://github.com/leejet/stable-diffusion.cpp/blob/master/examples/cli/README.md"
	SourceVLLMOnlineServing     = "https://docs.vllm.ai/en/latest/serving/online_serving/"
)

var optionCatalog = enrichOptionCatalog([]OptionDefinition{
	option(backendmode.Key, "Backend", LaneRuntime, ValueString, "", false, backendmode.Kobold, backendmode.LlamaSDCPP, backendmode.VLLM),
	option(unloadpolicy.Key, "Unload Policy", LaneRuntime, ValueStringList, "", false, backendmode.Kobold, backendmode.LlamaSDCPP, backendmode.VLLM),
	option(idleunload.Key, "Idle Unload Seconds", LaneRuntime, ValueNumber, "", false, backendmode.Kobold, backendmode.LlamaSDCPP, backendmode.VLLM),
	option(catalog.RunSeparateKey, "Run Separately", LaneRuntime, ValueBool, "", false, backendmode.Kobold, backendmode.LlamaSDCPP, backendmode.VLLM),
	option("vllm", "vLLM Runtime", LaneRuntime, ValueJSON, "", false, backendmode.VLLM),
	option("baseconfig", "Base Config", LaneRuntime, ValueString, "", false, "kobold"),
	option("config", "Config", LaneRuntime, ValueString, "", false, "kobold", "llama_sdcpp"),
	option("host", "Host", LaneRuntime, ValueString, "--host", false, "kobold", "llama_sdcpp"),
	option("port", "Port", LaneRuntime, ValueNumber, "--port", false, "kobold", "llama_sdcpp"),
	option("quiet", "Quiet", LaneRuntime, ValueBool, "", false, "kobold", "llama_sdcpp"),
	option("launch", "Launch", LaneRuntime, ValueBool, "", false, "kobold"),
	option("showgui", "Show GUI", LaneRuntime, ValueBool, "", false, "kobold"),
	option("skiplauncher", "Skip Launcher", LaneRuntime, ValueBool, "", false, "kobold"),
	option("admin", "Admin", LaneRuntime, ValueBool, "", false, "kobold"),
	option("adminpassword", "Admin Password", LaneRuntime, ValueString, "", false, "kobold"),
	option("admindir", "Admin Directory", LaneRuntime, ValueString, "", false, "kobold"),
	option("adminunloadtimeout", "Admin Unload Timeout", LaneRuntime, ValueNumber, "", false, "kobold"),
	option("routermode", "Router Mode", LaneRuntime, ValueBool, "", false, "kobold"),
	option("autoswapmode", "Auto Swap Mode", LaneRuntime, ValueBool, "", false, "kobold"),
	option("reqtimeout", "Request Timeout", LaneRuntime, ValueNumber, "", false, "kobold"),
	option("password", "Password", LaneRuntime, ValueString, "", false, "kobold"),
	option("ssl", "SSL", LaneRuntime, ValueJSON, "", false, "kobold"),
	option("nocertify", "No Certify", LaneRuntime, ValueBool, "", false, "kobold"),
	option("remotetunnel", "Remote Tunnel", LaneRuntime, ValueBool, "", false, "kobold"),
	option("multiuser", "Multi User", LaneRuntime, ValueNumber, "", false, "kobold", "llama_sdcpp"),
	option("queuelimit", "Queue Limit", LaneRuntime, ValueNumber, "", false, "kobold"),
	option("autoswapthreshold", "Auto Swap Threshold (MB)", LaneRuntime, ValueNumber, "", false, "kobold"),
	option("multiplayer", "Multiplayer", LaneRuntime, ValueBool, "", false, "kobold"),
	option("websearch", "Web Search", LaneRuntime, ValueBool, "", false, "kobold"),
	option("maxrequestsize", "Max Request Size", LaneRuntime, ValueNumber, "", false, "kobold"),
	option("onready", "On Ready", LaneRuntime, ValueString, "", false, "kobold"),
	option("preloadstory", "Preload Story", LaneRuntime, ValueString, "", false, "kobold"),
	option("savedatafile", "Save Data File", LaneRuntime, ValueString, "", false, "kobold"),
	option("mcp_enabled", "Enable MCP", LaneRuntime, ValueBool, "", false, "kobold", "llama_sdcpp"),
	option("mcp_servers", "MCP Servers", LaneRuntime, ValueJSON, "", false, "kobold", "llama_sdcpp"),
	option("downloaddir", "Download Directory", LaneRuntime, ValueString, "", false, "kobold"),
	option("parallelrequests", "Parallel Requests", LaneRuntime, ValueNumber, "", false, "kobold"),
	option("gendefaults", "Generation Defaults (added to each request by the router)", LaneRuntime, ValueJSON, "", false, "kobold"),
	option("gendefaultsoverwrite", "Overwrite Generation Defaults", LaneRuntime, ValueBool, "", false, "kobold"),
	option("defaultgenamt", "Default Generation Amount", LaneRuntime, ValueNumber, "", false, "kobold"),
	option("genlimit", "Generation Limit", LaneRuntime, ValueNumber, "", false, "kobold"),
	option("promptlimit", "Prompt Limit", LaneRuntime, ValueNumber, "", false, "kobold"),
	option("ratelimit", "Rate Limit", LaneRuntime, ValueNumber, "", false, "kobold"),
	option("debugmode", "Debug Mode", LaneRuntime, ValueNumber, "", false, "kobold"),
	option("device", "Device", LaneRuntime, ValueString, "--device", false, "kobold", "llama_sdcpp"),
	option("rpcmode", "RPC Mode", LaneRuntime, ValueString, "", false, "kobold", "llama_sdcpp"),
	option("rpcport", "RPC Port", LaneRuntime, ValueNumber, "", false, "kobold", "llama_sdcpp"),
	option("rpchost", "RPC Host", LaneRuntime, ValueString, "", false, "kobold", "llama_sdcpp"),
	option("rpcdevice", "RPC Device", LaneRuntime, ValueString, "", false, "kobold", "llama_sdcpp"),
	option("rpctargets", "RPC Targets", LaneRuntime, ValueString, "--rpc", false, "kobold", "llama_sdcpp"),
	option("model", "Model", LaneText, ValueJSON, "", false, "kobold", "llama_sdcpp"),
	option("model_param", "Model Path", LaneText, ValueString, modelFlag, false, "kobold", "llama_sdcpp"),
	option("nomodel", "No Model", LaneText, ValueBool, "", false, "kobold", "llama_sdcpp"),
	option("contextsize", "Context Size", LaneText, ValueNumber, "--ctx-size", false, "kobold", "llama_sdcpp"),
	option("threads", "Threads", LaneText, ValueNumber, "--threads", false, "kobold", "llama_sdcpp"),
	option("blasthreads", "BLAS Threads", LaneText, ValueNumber, "--threads-batch", false, "kobold", "llama_sdcpp"),
	option("batchsize", "Batch Size", LaneText, ValueNumber, "--batch-size", false, "kobold", "llama_sdcpp"),
	option("gpulayers", "GPU Layers", LaneText, ValueNumber, "--n-gpu-layers", false, "kobold", "llama_sdcpp"),
	option("splitmode", "Split Mode", LaneText, ValueString, "--split-mode", false, "kobold", "llama_sdcpp"),
	option("tensor_split", "Tensor Split", LaneText, ValueJSON, "--tensor-split", false, "kobold", "llama_sdcpp"),
	option("maingpu", "Main GPU", LaneText, ValueNumber, "--main-gpu", false, "kobold", "llama_sdcpp"),
	option("usemmap", "Use MMap", LaneText, ValueBool, loadModeFlag, false, "kobold", "llama_sdcpp"),
	option("usemlock", "Use MLock", LaneText, ValueBool, loadModeFlag, false, "kobold", "llama_sdcpp"),
	option("usedirectio", "Use Direct I/O", LaneText, ValueBool, "", false, "kobold"),
	option("load_mode", "Load Mode", LaneText, ValueString, loadModeFlag, false, "llama_sdcpp"),
	option("lazy_mode", "Lazy Tensor Reads", LaneText, ValueString, "--lazy-mode", false, "kobold", "llama_sdcpp"),
	option("reasoning_preserve", "Reasoning Preserve", LaneText, ValueBool, "--reasoning-preserve", false, "llama_sdcpp"),
	option("quantkv", "KV Cache Quant", LaneText, ValueString, "--cache-type-k", false, "kobold", "llama_sdcpp"),
	option("cache_type_k", "Cache Type K", LaneText, ValueString, "--cache-type-k", false, "llama_sdcpp"),
	option("cache_type_v", "Cache Type V", LaneText, ValueString, "--cache-type-v", false, "llama_sdcpp"),
	option("parallel", "Parallel Slots", LaneText, ValueNumber, "--parallel", false, "llama_sdcpp"),
	option("cont_batching", "Continuous Batching", LaneText, ValueBool, "--cont-batching", false, "llama_sdcpp"),
	option("ubatchsize", "Micro Batch Size", LaneText, ValueNumber, "--ubatch-size", false, "kobold", "llama_sdcpp"),
	option("paralleltotalcontext", "Parallel Total Context", LaneText, ValueNumber, "", false, "kobold"),
	option("moe_cache_mib", "MoE Expert GPU Cache (MiB)", LaneText, ValueNumber, "--moe-cache-mib", false, "kobold", "llama_sdcpp"),
	option("moe_cache_cpu_share", "MoE Cache CPU Share", LaneText, ValueNumber, "--moe-cache-cpu-share", false, "llama_sdcpp"),
	option("cache_ram", "Prompt Cache RAM", LaneText, ValueNumber, "--cache-ram", false, "llama_sdcpp"),
	option("ctx_checkpoints", "Context Checkpoints", LaneText, ValueNumber, "--ctx-checkpoints", false, "llama_sdcpp"),
	option("kv_unified", "Unified KV", LaneText, ValueBool, "--kv-unified", false, "llama_sdcpp"),
	option("kv_unified_per_slot", "Unified KV Per Slot", LaneText, ValueNumber, "--kv-unified-per-slot", false, "llama_sdcpp"),
	option("cache_idle_slots", "Cache Idle Slots", LaneText, ValueBool, "--cache-idle-slots", false, "llama_sdcpp"),
	option("swa_full", "Full SWA Cache", LaneText, ValueBool, "--swa-full", false, "llama_sdcpp"),
	option("usecuda", "Use CUDA", LaneText, ValueJSON, "", false, "kobold"),
	option("usecublas", "Use cuBLAS", LaneText, ValueBool, "", true, "kobold"),
	option("usevulkan", "Use Vulkan", LaneText, ValueJSON, "", false, "kobold"),
	option("usecpu", "Use CPU", LaneText, ValueBool, "", false, "kobold"),
	option("flashattention", "Flash Attention", LaneText, ValueBool, "--flash-attn", false, "kobold", "llama_sdcpp"),
	option("noflashattention", "No Flash Attention", LaneText, ValueBool, "--flash-attn", false, "kobold"),
	option("lowvram", "Low VRAM", LaneText, ValueBool, "", false, "kobold"),
	option("no_op_offload", "Disable Host Op Offload", LaneText, ValueBool, "--no-op-offload", false, "kobold", "llama_sdcpp"),
	option("nommq", "No MMQ", LaneText, ValueBool, "", false, "kobold"),
	option("autofit", "Auto Fit", LaneText, ValueBool, "--fit", false, "kobold", "llama_sdcpp"),
	option("blasbatchsize", "BLAS Batch Size", LaneText, ValueNumber, "", false, "kobold"),
	option("reasoningeffort", "Reasoning Effort", LaneText, ValueString, "", false, "kobold"),
	option("usemtp", "Use MTP", LaneText, ValueBool, "", false, "kobold"),
	option("swapadding", "Swap Adding", LaneText, ValueNumber, "", false, "kobold"),
	option("useswa", "Use SWA", LaneText, ValueBool, "", false, "kobold"),
	option("noswa", "No SWA", LaneText, ValueBool, "", false, "kobold"),
	option("smartcache", "Smart Cache", LaneText, ValueNumber, "", false, "kobold"),
	option("smartcontext", "Smart Context", LaneText, ValueBool, "", false, "kobold"),
	option("contbatch", "Continuous Batch", LaneText, ValueBool, "", false, "kobold"),
	option("pipelineparallel", "Pipeline Parallel", LaneText, ValueBool, "", false, "kobold"),
	option("nopipelineparallel", "No Pipeline Parallel", LaneText, ValueBool, "", false, "kobold"),
	option("chatcompletionsadapter", "Chat Completions Adapter", LaneText, ValueString, "", false, "kobold"),
	option("moecpu", "MoE CPU", LaneText, ValueNumber, "", false, "kobold"),
	option("ffncpu", "FFN CPU", LaneText, ValueNumber, "", false, "kobold"),
	option("n_cpu_ffn", "CPU FFN Layers", LaneText, ValueNumber, "--n-cpu-ffn", false, "llama_sdcpp"),
	option("moeexperts", "MoE Experts", LaneText, ValueNumber, "", false, "kobold"),
	option("nobostoken", "No BOS Token", LaneText, ValueBool, "", false, "kobold"),
	option("ropeconfig", "RoPE Config", LaneText, ValueJSON, "", false, "kobold", "llama_sdcpp"),
	option("overridenativecontext", "Override Native Context", LaneText, ValueNumber, "", false, "kobold"),
	option("overridekv", "Override KV", LaneText, ValueJSON, "--override-kv", false, "kobold", "llama_sdcpp"),
	option("overridetensors", "Override Tensors", LaneText, ValueString, "--override-tensor", false, "kobold", "llama_sdcpp"),
	option("lora", "LoRA", LaneText, ValueJSON, "--lora", false, "kobold", "llama_sdcpp"),
	option("loramult", "LoRA Multiplier", LaneText, ValueNumber, "", false, "kobold"),
	option("draftmodel", "Draft Model", LaneText, ValueString, "--model-draft", false, "kobold", "llama_sdcpp"),
	option("draftamount", "Draft Amount", LaneText, ValueNumber, "--spec-draft-n-max", false, "kobold", "llama_sdcpp"),
	option("draftgpulayers", "Draft GPU Layers", LaneText, ValueNumber, "--spec-draft-ngl", false, "kobold", "llama_sdcpp"),
	option("draftgpusplit", "Draft GPU Split", LaneText, ValueJSON, "", false, "kobold"),
	option("draft_dflash", "Draft DFlash", LaneText, ValueBool, specTypeFlag, false, "llama_sdcpp"),
	option("draft_dspark", "Draft DSpark", LaneText, ValueBool, specTypeFlag, false, "llama_sdcpp"),
	option("spec_type", "Speculative Type", LaneText, ValueString, specTypeFlag, false, "llama_sdcpp"),
	option("spec_draft_type_k", "Draft Cache Type K", LaneText, ValueString, "--spec-draft-type-k", false, "llama_sdcpp"),
	option("spec_draft_type_v", "Draft Cache Type V", LaneText, ValueString, "--spec-draft-type-v", false, "llama_sdcpp"),
	option("spec_draft_p_min", "Draft Minimum Probability", LaneText, ValueNumber, "--spec-draft-p-min", false, "llama_sdcpp"),
	option("spec_draft_n_ubatch", "Draft Micro Batch Size", LaneText, ValueNumber, "--spec-draft-n-ubatch", false, "llama_sdcpp"),
	option("spec_draft_sampling", "Draft Sampling", LaneText, ValueString, "--spec-draft-sampling", false, "llama_sdcpp"),
	option("shard", "Model Shards", LaneText, ValueJSON, "--shard", false, "llama_sdcpp"),
	option("jinja", "Jinja", LaneText, ValueBool, "--jinja", false, "kobold", "llama_sdcpp"),
	option("jinja_tools", "Jinja Tools", LaneText, ValueBool, "", false, "kobold", "llama_sdcpp"),
	option("jinja_kwargs", "Jinja Kwargs", LaneText, ValueJSON, "", false, "kobold", "llama_sdcpp"),
	option(jinjaPrecedenceKey, "Jinja Kwargs Precedence", LaneText, ValueString, "", false, "kobold", "llama_sdcpp"),
	option("jinjatemplate", "Jinja Template", LaneText, ValueString, "", false, "kobold", "llama_sdcpp"),
	option("jinjathink", "Jinja Think", LaneText, ValueString, "", false, "kobold", "llama_sdcpp"),
	option("mmproj", "Multimodal Projector", LaneMultimodal, ValueJSON, "--mmproj", false, "kobold", "llama_sdcpp"),
	option("mmprojcpu", "Projector On CPU", LaneMultimodal, ValueBool, "--no-mmproj-offload", false, "kobold", "llama_sdcpp"),
	option("mmproj_auto", "Automatically Find Projector", LaneMultimodal, ValueBool, "--mmproj-auto", false, "llama_sdcpp"),
	option("mmproj_device", "Projector Device", LaneMultimodal, ValueString, "--mmproj-device", false, "llama_sdcpp"),
	option("visionmaxres", "Vision Max Resolution", LaneMultimodal, ValueNumber, "", false, "kobold", "llama_sdcpp"),
	option("visionmintokens", "Vision Min Tokens", LaneMultimodal, ValueNumber, "--image-min-tokens", false, "kobold", "llama_sdcpp"),
	option("visionmaxtokens", "Vision Max Tokens", LaneMultimodal, ValueNumber, "--image-max-tokens", false, "kobold", "llama_sdcpp"),
	option("video_fps", "Video Frame Rate", LaneMultimodal, ValueNumber, "--video-fps", false, "llama_sdcpp"),
	option("video_timestamp_interval", "Video Timestamp Interval", LaneMultimodal, ValueNumber, "--video-timestamp-interval", false, "llama_sdcpp"),
	option("media_allow_private_urls", "Allow Private Media URLs", LaneMultimodal, ValueBool, "--media-allow-private-urls", false, "llama_sdcpp"),
	option("embeddingsmodel", "Embeddings Model", LaneEmbeddings, ValueString, modelFlag, false, "kobold", "llama_sdcpp"),
	option("embeddingsmaxctx", "Embeddings Max Context", LaneEmbeddings, ValueNumber, "", false, "kobold", "llama_sdcpp"),
	option("embeddingsgpu", "Embeddings GPU", LaneEmbeddings, ValueBool, "", false, "kobold", "llama_sdcpp"),
	option("run_embed_separate", "Run Embeddings Separately", LaneEmbeddings, ValueBool, "", false, "kobold", "llama_sdcpp"),
	option("pooling", "Pooling", LaneEmbeddings, ValueString, "--pooling", false, "llama_sdcpp"),
	option("api_key_file", "API Key File", LaneRuntime, ValueString, "--api-key-file", false, "llama_sdcpp"),
	option("log_prompts_dir", "Prompt Log Directory", LaneRuntime, ValueString, "--log-prompts-dir", false, "llama_sdcpp"),
	option("reasoning_effort", "Reasoning Effort", LaneText, ValueString, "--reasoning-effort", false, "llama_sdcpp"),
	option("decision_type", "Decision Model Type", LaneText, ValueString, "", false, backendmode.LlamaSDCPP, backendmode.VLLM),
	option(catalog.DecisionDefaultKey, "Default Decision Model", LaneText, ValueBool, "", false, backendmode.LlamaSDCPP, backendmode.VLLM),
	option("tools_runtime", "Tools Runtime", LaneRuntime, ValueString, "--tools-runtime", false, "llama_sdcpp"),
	option("agent", "Agent Mode", LaneRuntime, ValueBool, "--agent", false, "llama_sdcpp"),
	option("ui_agent", "Llama Chat Agent Mode", LaneRuntime, ValueBool, "--ui-agent", false, "llama_sdcpp"),
	option("models_dir", "Models Directory", LaneRuntime, ValueString, "--models-dir", false, "llama_sdcpp"),
	option("models_preset", "Models Preset", LaneRuntime, ValueString, "--models-preset", false, "llama_sdcpp"),
	option("models_max", "Max Loaded Models", LaneRuntime, ValueNumber, "--models-max", false, "llama_sdcpp"),
	option("models_autoload", "Models Autoload", LaneRuntime, ValueBool, "--models-autoload", false, "llama_sdcpp"),
	option("sse_ping_interval", "SSE Ping Interval", LaneRuntime, ValueNumber, "--sse-ping-interval", false, "llama_sdcpp"),
	option("sdmodel", "Image Model", LaneImage, ValueString, modelFlag, false, "kobold", "llama_sdcpp"),
	option("sddiffusionmodel", "Diffusion Model", LaneImage, ValueString, "--diffusion-model", false, "llama_sdcpp"),
	option("sdhighnoisediffusionmodel", "High Noise Diffusion Model", LaneImage, ValueString, "--high-noise-diffusion-model", false, "llama_sdcpp"),
	option("sdunconddiffusionmodel", "Unconditional Diffusion Model", LaneImage, ValueString, "--uncond-diffusion-model", false, "llama_sdcpp"),
	option("sdllm", "Image LLM", LaneImage, ValueString, "--llm", false, "kobold", "llama_sdcpp"),
	option("sdllmvision", "Image LLM Vision", LaneImage, ValueString, "--llm_vision", false, "llama_sdcpp"),
	option("sdtokenizer", "Image Tokenizer", LaneImage, ValueString, "--tokenizer", false, "llama_sdcpp"),
	option("sdclipvision", "CLIP Vision", LaneImage, ValueString, "--clip_vision", false, "llama_sdcpp"),
	option("sdipadapter", "IP Adapter", LaneImage, ValueString, "", false, "llama_sdcpp"),
	option("sdmotionmodule", "Motion Module", LaneImage, ValueString, "", false, "llama_sdcpp"),
	option("sdembeddingsconnectors", "Embedding Connectors", LaneImage, ValueJSON, "--embeddings-connectors", false, "llama_sdcpp"),
	option("sdcontrolnet", "ControlNet", LaneImage, ValueString, "--control-net", false, "llama_sdcpp"),
	option("sdpulidweights", "PuLID Weights", LaneImage, ValueString, "", false, "llama_sdcpp"),
	option("sdpulididembedding", "PuLID ID Embedding", LaneImage, ValueString, "", false, "llama_sdcpp"),
	option("sdpulididweight", "PuLID ID Weight", LaneImage, ValueNumber, "", false, "llama_sdcpp"),
	option("sdupscaler", "Upscaler", LaneImage, ValueString, "", false, "kobold"),
	option("sdvae", "VAE", LaneImage, ValueString, "--vae", false, "kobold", "llama_sdcpp"),
	option("sdvaeauto", "Auto VAE", LaneImage, ValueBool, "", false, "kobold"),
	option("sdaudiovae", "Audio VAE", LaneImage, ValueString, "--audio-vae", false, "kobold", "llama_sdcpp"),
	option("sdaudioencoder", "Audio Encoder", LaneImage, ValueString, "--audio-encoder", false, "llama_sdcpp"),
	option("sdt5xxl", "T5 XXL", LaneImage, ValueString, "--t5xxl", false, "kobold", "llama_sdcpp"),
	option("sdclip1", "CLIP 1", LaneImage, ValueString, "--clip_l", false, "kobold", "llama_sdcpp"),
	option("sdclip2", "CLIP 2", LaneImage, ValueString, "--clip_g", false, "kobold", "llama_sdcpp"),
	option("sdclipl", "CLIP L", LaneImage, ValueString, "--clip_l", false, "kobold", "llama_sdcpp"),
	option("sdclipg", "CLIP G", LaneImage, ValueString, "--clip_g", false, "kobold", "llama_sdcpp"),
	option("sdphotomaker", "PhotoMaker", LaneImage, ValueString, "", false, "kobold"),
	option("sdlora", "Image LoRA", LaneImage, ValueJSON, "", false, "kobold", "llama_sdcpp"),
	option("sdloramodeldir", "LoRA Model Directory", LaneImage, ValueString, "--lora-model-dir", false, "llama_sdcpp"),
	option("sdhiresupscalersdir", "Hires Upscalers Directory", LaneImage, ValueString, "--hires-upscalers-dir", false, "llama_sdcpp"),
	option("sdloramult", "Image LoRA Multiplier", LaneImage, ValueJSON, "", false, "kobold"),
	option("sdquant", "Image Quant", LaneImage, ValueNumber, "--sdquant", false, "kobold"),
	option("sdtiledvae", "Tiled VAE", LaneImage, ValueNumber, "--vae-tiling", false, "kobold", "llama_sdcpp"),
	option("sdmaingpu", "Image Main GPU", LaneImage, ValueString, "", false, "kobold", "llama_sdcpp"),
	option("sdvaedevice", "VAE Device", LaneImage, ValueString, "", false, "kobold", "llama_sdcpp"),
	option("sdclipdevice", "CLIP Device", LaneImage, ValueString, "", false, "kobold", "llama_sdcpp"),
	option("sdflashattention", "Image Flash Attention", LaneImage, ValueBool, "--flash-attn", false, "kobold", "llama_sdcpp"),
	option("sdflashattentionmode", "Image Flash Attention Mode", LaneImage, ValueString, "--flash-attn", false, "llama_sdcpp"),
	option("sddiffusionflashattention", "Diffusion Flash Attention", LaneImage, ValueBool, "--flash-attn", false, "llama_sdcpp"),
	option("sdsageattention", "SageAttention", LaneImage, ValueBool, "--sage-attn", false, "llama_sdcpp"),
	option("sdlinearscale", "Linear Scale", LaneImage, ValueNumber, "--linear-scale", false, "llama_sdcpp"),
	option("sdattnscale", "Attention Scale", LaneImage, ValueNumber, "--attn-scale", false, "llama_sdcpp"),
	option("sdconvdirectmode", "Image Conv Direct Mode", LaneImage, ValueString, "--conv-direct", false, "llama_sdcpp"),
	option("sddiffusionconvdirect", "Diffusion Conv Direct", LaneImage, ValueBool, "--conv-direct", false, "llama_sdcpp"),
	option("sdvaeconvdirect", "VAE Conv Direct", LaneImage, ValueBool, "--conv-direct", false, "llama_sdcpp"),
	option("sdbatchedcfg", "Batched CFG", LaneImage, ValueBool, "--batched-cfg", false, "llama_sdcpp"),
	option("sdoffloadcpu", "Offload To CPU", LaneImage, ValueBool, "--offload-to-cpu", false, "kobold", "llama_sdcpp"),
	option("sdvaecpu", "VAE On CPU", LaneImage, ValueBool, "--vae-on-cpu", false, "kobold", "llama_sdcpp"),
	option("sdclipgpu", "CLIP GPU", LaneImage, ValueBool, "", false, "kobold"),
	option("sdthreads", "Image Threads", LaneImage, ValueNumber, "--threads", false, "kobold", "llama_sdcpp"),
	option("sdconvdirect", "Conv Direct", LaneImage, ValueString, "", false, "kobold"),
	option("sdvramlimit", "Image VRAM Limit", LaneImage, ValueNumber, "", false, "kobold"),
	option("sdclamped", "SD Clamped", LaneImage, ValueNumber, "", false, "kobold"),
	option("sdclampedsoft", "SD Soft Clamp", LaneImage, ValueNumber, "", false, "kobold"),
	option("enableguidance", "Enable Guidance", LaneImage, ValueBool, "", false, "kobold"),
	option("sdgendefaults", "Image Generation Defaults", LaneImage, ValueJSON, "", false, "kobold"),
	option("sdconfig", "Image Config", LaneImage, ValueString, "", false, "kobold"),
	option("sampling_method", "Sampling Method", LaneImage, ValueString, "--sampling-method", false, "llama_sdcpp"),
	option("high_noise_sampling_method", "High Noise Sampling Method", LaneImage, ValueString, "", false, "llama_sdcpp"),
	option("scheduler", "Scheduler", LaneImage, ValueString, "--scheduler", false, "llama_sdcpp"),
	option("sdbackend", "Image Backend", LaneImage, ValueString, "--backend", false, "llama_sdcpp"),
	option("sdparamsbackend", "Image Params Backend", LaneImage, ValueString, "--params-backend", false, "llama_sdcpp"),
	option("sdrpcservers", "Image RPC Servers", LaneImage, ValueJSON, "--rpc-servers", false, "llama_sdcpp"),
	option("sdmaxvram", "Image Max VRAM", LaneImage, ValueString, "--max-vram", false, "llama_sdcpp"),
	option("sdmaxram", "Image Max RAM (GiB)", LaneImage, ValueString, "--max-ram", false, "llama_sdcpp"),
	option("sdlineartype", "Image Linear Type", LaneImage, ValueString, "--linear-type", false, "llama_sdcpp"),
	option("sdweightresidencyttl", "Image Weight Residency TTL (s)", LaneImage, ValueNumber, "--weight-residency-ttl", false, "llama_sdcpp"),
	option("sdeagerload", "Image Eager Load", LaneImage, ValueBool, "--eager-load", false, "llama_sdcpp"),
	option("sdstreamlayers", "Stream Layers", LaneImage, ValueBool, "", false, "llama_sdcpp"),
	option("sdstreaming", "Streaming", LaneImage, ValueBool, "", false, "llama_sdcpp"),
	option("sdautofit", "Image Auto Fit", LaneImage, ValueBool, "--auto-fit", false, "llama_sdcpp"),
	option("sdconditioningcachesize", "Conditioning Cache Size", LaneImage, ValueNumber, "--conditioning-cache-size", false, "llama_sdcpp"),
	option("sdmaxpendingjobs", "Max Pending Image Jobs", LaneImage, ValueNumber, "--max-pending-jobs", false, "llama_sdcpp"),
	option("sdcompletedttlseconds", "Completed Image Job Retention (s)", LaneImage, ValueNumber, "--completed-ttl-seconds", false, "llama_sdcpp"),
	option("sddisableprefetch", "Disable Prefetch", LaneImage, ValueBool, "--disable-prefetch", false, "llama_sdcpp"),
	option("sddisablesegmentedcompute", "Disable Segmented Compute", LaneImage, ValueBool, "--disable-segmented-compute", false, "llama_sdcpp"),
	option("sdloglevel", "Image Log Level", LaneImage, ValueString, "--log-level", false, "llama_sdcpp"),
	option("sdmodelargs", "Image Model Args", LaneImage, ValueString, "--model-args", false, "llama_sdcpp"),
	option("sdextrasampleargs", "Extra Sample Args", LaneImage, ValueString, "--extra-sample-args", false, "llama_sdcpp"),
	option("sdextratilingargs", "Extra Tiling Args", LaneImage, ValueString, "--extra-tiling-args", false, "llama_sdcpp"),
	option("sdimagepreprocess", "Image Preprocess Rules", LaneImage, ValueJSON, "", false, "llama_sdcpp"),
	option("sdsplitmode", "Image Split Mode", LaneImage, ValueString, "--split-mode", false, "llama_sdcpp"),
	option("sdcircular", "Circular Padding", LaneImage, ValueBool, "--circular", false, "llama_sdcpp"),
	option("sdcircularx", "Circular Padding X", LaneImage, ValueBool, "--circularx", false, "llama_sdcpp"),
	option("sdcirculary", "Circular Padding Y", LaneImage, ValueBool, "--circulary", false, "llama_sdcpp"),
	option("sdtensortyperules", "Tensor Type Rules", LaneImage, ValueJSON, "--tensor-type-rules", false, "llama_sdcpp"),
	option("sdvaeformat", "VAE Format", LaneImage, ValueString, "--vae-format", false, "llama_sdcpp"),
	option("type", "Type", LaneImage, ValueString, "--type", false, "llama_sdcpp"),
	option("rng", "RNG", LaneImage, ValueString, "--rng", false, "llama_sdcpp"),
	option("sampler_rng", "Sampler RNG", LaneImage, ValueString, "--sampler-rng", false, "llama_sdcpp"),
	option("prediction", "Prediction", LaneImage, ValueString, "--prediction", false, "llama_sdcpp"),
	option("lora_apply_mode", "LoRA Apply Mode", LaneImage, ValueString, "--lora-apply-mode", false, "llama_sdcpp"),
	option("cache_mode", "Cache Mode", LaneImage, ValueString, "--cache-mode", false, "llama_sdcpp"),
	option("cache_option", "Cache Option", LaneImage, ValueString, "--cache-option", false, "llama_sdcpp"),
	option("whispermodel", "Whisper Model", LaneVoice, ValueString, modelFlag, false, "kobold", "llama_sdcpp"),
	option("transcribemodel", "Transcription Model", LaneVoice, ValueString, "", false, "kobold"),
	option("transcribealigner", "Transcription Aligner (word timestamps)", LaneVoice, ValueString, "", false, "kobold"),
	option("ttsmodel", "TTS Model", LaneVoice, ValueString, modelFlag, false, "kobold", "llama_sdcpp"),
	option("ttswavtokenizer", "TTS WAV Tokenizer / Codec MMProj", LaneVoice, ValueString, "--mmproj", false, "kobold", "llama_sdcpp"),
	option("talkermodel", "Talker Model", LaneVoice, ValueString, "", false, "kobold"),
	option("code2wavmodel", "Code2WAV Model", LaneVoice, ValueString, "", false, "kobold"),
	option("realtime", "Realtime Audio Sessions", LaneVoice, ValueBool, "", false, "llama_sdcpp"),
	option("whispercpp_processors", "Whisper Processors", LaneVoice, ValueNumber, "--processors", false, "llama_sdcpp"),
	option("whispercpp_offset_t", "Whisper Time Offset", LaneVoice, ValueNumber, "--offset-t", false, "llama_sdcpp"),
	option("whispercpp_offset_n", "Whisper Segment Offset", LaneVoice, ValueNumber, "--offset-n", false, "llama_sdcpp"),
	option("whispercpp_duration", "Whisper Duration", LaneVoice, ValueNumber, "--duration", false, "llama_sdcpp"),
	option("whispercpp_max_context", "Whisper Max Context", LaneVoice, ValueNumber, "--max-context", false, "llama_sdcpp"),
	option("whispercpp_max_len", "Whisper Max Segment Length", LaneVoice, ValueNumber, "--max-len", false, "llama_sdcpp"),
	option("whispercpp_split_on_word", "Whisper Split On Word", LaneVoice, ValueBool, "--split-on-word", false, "llama_sdcpp"),
	option("whispercpp_best_of", "Whisper Best Of", LaneVoice, ValueNumber, "--best-of", false, "llama_sdcpp"),
	option("whispercpp_beam_size", "Whisper Beam Size", LaneVoice, ValueNumber, "--beam-size", false, "llama_sdcpp"),
	option("whispercpp_audio_ctx", "Whisper Audio Context", LaneVoice, ValueNumber, "--audio-ctx", false, "llama_sdcpp"),
	option("whispercpp_word_threshold", "Whisper Word Threshold", LaneVoice, ValueNumber, "--word-thold", false, "llama_sdcpp"),
	option("whispercpp_entropy_threshold", "Whisper Entropy Threshold", LaneVoice, ValueNumber, "--entropy-thold", false, "llama_sdcpp"),
	option("whispercpp_logprob_threshold", "Whisper Log Probability Threshold", LaneVoice, ValueNumber, "--logprob-thold", false, "llama_sdcpp"),
	option("whispercpp_no_speech_threshold", "Whisper No Speech Threshold", LaneVoice, ValueNumber, "--no-speech-thold", false, "llama_sdcpp"),
	option("whispercpp_debug", "Whisper Debug", LaneVoice, ValueBool, "--debug-mode", false, "llama_sdcpp"),
	option("whispercpp_translate", "Whisper Translate", LaneVoice, ValueBool, "--translate", false, "llama_sdcpp"),
	option("whispercpp_diarize", "Whisper Diarize", LaneVoice, ValueBool, "--diarize", false, "llama_sdcpp"),
	option("whispercpp_tiny_diarize", "Whisper Tiny Diarize", LaneVoice, ValueBool, "--tinydiarize", false, "llama_sdcpp"),
	option("whispercpp_no_fallback", "Whisper Disable Fallback", LaneVoice, ValueBool, "--no-fallback", false, "llama_sdcpp"),
	option("whispercpp_no_context", "Whisper Disable Previous Context", LaneVoice, ValueBool, "", false, "llama_sdcpp"),
	option("whispercpp_language", "Whisper Language", LaneVoice, ValueString, "--language", false, "llama_sdcpp"),
	option("whispercpp_detect_language", "Whisper Detect Language Only", LaneVoice, ValueBool, "--detect-language", false, "llama_sdcpp"),
	option("whispercpp_prompt", "Whisper Prompt", LaneVoice, ValueString, "--prompt", false, "llama_sdcpp"),
	option("whispercpp_carry_initial_prompt", "Whisper Carry Initial Prompt", LaneVoice, ValueBool, "--carry-initial-prompt", false, "llama_sdcpp"),
	option("whispercpp_openvino_device", "Whisper OpenVINO Device", LaneVoice, ValueString, "--ov-e-device", false, "llama_sdcpp"),
	option("whispercpp_dtw", "Whisper DTW", LaneVoice, ValueString, "--dtw", false, "llama_sdcpp"),
	option("whispercpp_suppress_non_speech", "Whisper Suppress Non Speech", LaneVoice, ValueBool, "--suppress-nst", false, "llama_sdcpp"),
	option("whispercpp_print_special", "Whisper Print Special Tokens", LaneVoice, ValueBool, "--print-special", false, "llama_sdcpp"),
	option("whispercpp_print_colors", "Whisper Print Colors", LaneVoice, ValueBool, "--print-colors", false, "llama_sdcpp"),
	option("whispercpp_print_realtime", "Whisper Print Realtime", LaneVoice, ValueBool, "--print-realtime", false, "llama_sdcpp"),
	option("whispercpp_print_progress", "Whisper Print Progress", LaneVoice, ValueBool, "--print-progress", false, "llama_sdcpp"),
	option("whispercpp_no_timestamps", "Whisper Disable Timestamps", LaneVoice, ValueBool, "--no-timestamps", false, "llama_sdcpp"),
	option("whispercpp_language_probabilities", "Whisper Include Language Probabilities", LaneVoice, ValueBool, "--no-language-probabilities when false", false, "llama_sdcpp"),
	option("whispercpp_vad", "Whisper VAD", LaneVoice, ValueBool, "--vad", false, "llama_sdcpp"),
	option("whispercpp_vad_model", "Whisper VAD Model", LaneVoice, ValueString, "--vad-model", false, "llama_sdcpp"),
	option("whispercpp_vad_threshold", "Whisper VAD Threshold", LaneVoice, ValueNumber, "--vad-threshold", false, "llama_sdcpp"),
	option("whispercpp_vad_min_speech_duration_ms", "Whisper VAD Minimum Speech", LaneVoice, ValueNumber, "--vad-min-speech-duration-ms", false, "llama_sdcpp"),
	option("whispercpp_vad_min_silence_duration_ms", "Whisper VAD Minimum Silence", LaneVoice, ValueNumber, "--vad-min-silence-duration-ms", false, "llama_sdcpp"),
	option("whispercpp_vad_max_speech_duration_s", "Whisper VAD Maximum Speech", LaneVoice, ValueNumber, "--vad-max-speech-duration-s", false, "llama_sdcpp"),
	option("whispercpp_vad_speech_pad_ms", "Whisper VAD Speech Padding", LaneVoice, ValueNumber, "--vad-speech-pad-ms", false, "llama_sdcpp"),
	option("whispercpp_vad_samples_overlap", "Whisper VAD Sample Overlap", LaneVoice, ValueNumber, "--vad-samples-overlap", false, "llama_sdcpp"),
	option("ttsdir", "TTS Directory", LaneVoice, ValueString, "", false, "kobold"),
	option("ttsgpu", "TTS GPU", LaneVoice, ValueBool, "", false, "kobold"),
	option("ttsmaxlen", "TTS Max Words", LaneVoice, ValueNumber, "", false, "kobold"),
	option("ttsthreads", "TTS Threads", LaneVoice, ValueNumber, "", false, "kobold"),
	option("musicllm", "Music LLM", LaneMusic, ValueString, "", false, "kobold"),
	option("musicembeddings", "Music Embeddings", LaneMusic, ValueString, "", false, "kobold"),
	option("musicdiffusion", "Music Diffusion", LaneMusic, ValueString, "", false, "kobold"),
	option("musicvae", "Music VAE", LaneMusic, ValueString, "", false, "kobold"),
	option("musiclowvram", "Music Low VRAM", LaneMusic, ValueBool, "", false, "kobold"),
})

var catalogByKey = buildOptionByKey()

func option(key string, name string, lane string, valueType string, nativeFlag string, cudaOnly bool, backends ...string) OptionDefinition {
	return OptionDefinition{
		Key:        key,
		Name:       name,
		Lane:       lane,
		Section:    defaultSection(lane),
		ValueType:  valueType,
		Backends:   backends,
		NativeFlag: nativeFlag,
		CUDAOnly:   cudaOnly,
		Known:      true,
	}
}

func OptionCatalog() []OptionDefinition {
	values := make([]OptionDefinition, 0, len(optionCatalog))
	for _, definition := range optionCatalog {
		values = append(values, definition.detached())
	}
	sort.Slice(values, func(left, right int) bool {
		return optionSortKey(values[left].Key) < optionSortKey(values[right].Key)
	})
	return values
}

func optionSortKey(key string) string {
	if key == jinjaPrecedenceKey {
		return catalog.JinjaKwargsKey + "~"
	}
	return key
}

func ObservedOptions(models []Options) []OptionDefinition {
	known := catalogByKey
	seen := map[string]struct{}{}
	values := make([]OptionDefinition, 0)
	for _, options := range models {
		for key := range options {
			key = strings.TrimSpace(key)
			if key == "" {
				continue
			}
			if _, ok := known[key]; ok {
				continue
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			values = append(values, OptionDefinition{
				Key:       key,
				Name:      titleFromKey(key),
				Lane:      LaneCommon,
				Section:   SectionOther,
				ValueType: ValueJSON,
				Known:     false,
			})
		}
	}
	sort.Slice(values, func(left, right int) bool {
		return values[left].Key < values[right].Key
	})
	return values
}

func FilterOptionsForKinds(options Options, components []Component) Options {
	if len(options) == 0 {
		return nil
	}
	allowed := lanesForComponents(components)
	filtered := Options{}
	for key, value := range options {
		definition, ok := catalogByKey[key]
		if !ok || definition.Lane == LaneCommon || definition.Lane == LaneRuntime || allowed[definition.Lane] {
			filtered[key] = cloneRaw(value)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

func OptionDefinitionForKey(key string) (OptionDefinition, bool) {
	value, ok := catalogByKey[strings.TrimSpace(key)]
	return value.detached(), ok
}

func IsCUDAOnlyOption(key string) bool {
	definition, ok := OptionDefinitionForKey(key)
	return ok && definition.CUDAOnly
}

func BackendModeOption(options Options) (string, bool, error) {
	value, ok := options[backendmode.Key]
	if !ok || len(value) == 0 || strings.EqualFold(strings.TrimSpace(string(value)), "null") {
		return "", false, nil
	}
	var mode string
	if err := json.Unmarshal(value, &mode); err != nil {
		return "", true, err
	}
	mode = backendmode.Normalize(mode)
	if mode == "" {
		return "", false, nil
	}
	if !backendmode.Valid(mode) {
		_, err := backendmode.Resolve(mode, "")
		return "", true, err
	}
	return mode, true, nil
}

func UnloadPolicyOption(options Options) (unloadpolicy.Selection, bool, error) {
	return unloadpolicy.ResolveSelectionRaw(options)
}

func lanesForComponents(components []Component) map[string]bool {
	allowed := map[string]bool{}
	for _, component := range components {
		switch component.Kind {
		case KindText:
			allowed[LaneText] = true
			allowed[LaneMultimodal] = true
		case KindImage:
			allowed[LaneImage] = true
		case KindEmbeddings:
			allowed[LaneEmbeddings] = true
			allowed[LaneText] = true
		case KindVoice:
			allowed[LaneVoice] = true
		case KindMusic:
			allowed[LaneMusic] = true
		}
	}
	return allowed
}

func buildOptionByKey() map[string]OptionDefinition {
	values := make(map[string]OptionDefinition, len(optionCatalog))
	for _, definition := range optionCatalog {
		values[definition.Key] = definition
	}
	return values
}

type optionMetadata struct {
	choices          []string
	choicesByBackend map[string][]string
	modelRole        string
	defaultValue     string
	source           string
	section          string
	legacy           bool
}

func enrichOptionCatalog(values []OptionDefinition) []OptionDefinition {
	for index := range values {
		metadata := optionMetadataByKey[values[index].Key]
		if metadata.section != "" {
			values[index].Section = metadata.section
		}
		if len(metadata.choices) > 0 {
			values[index].Choices = append([]string{}, metadata.choices...)
		}
		values[index].ChoicesByBackend = cloneChoicesByBackend(metadata.choicesByBackend)
		values[index].ModelRole = metadata.modelRole
		values[index].Default = metadata.defaultValue
		values[index].Source = metadata.source
		values[index].Legacy = metadata.legacy
		if values[index].Source == "" {
			if strings.HasPrefix(values[index].Key, "whispercpp_") {
				values[index].Source = SourceWhisperCPPServer
			} else {
				values[index].Source = defaultSource(values[index].Backends)
			}
		}
	}
	aliases := make([]OptionDefinition, 0)
	for _, value := range values {
		if value.Source != SourceLlamaCPPServer || len(value.Backends) != 1 || value.Backends[0] != backendmode.LlamaSDCPP || strings.HasPrefix(value.Key, "llama_") {
			continue
		}
		alias := value
		alias.Key = "llama_" + value.Key
		alias.Name = "Llama " + value.Name
		aliases = append(aliases, alias)
	}
	return append(values, aliases...)
}

var optionMetadataByKey = map[string]optionMetadata{
	"backend_mode":               meta(values(backendmode.Kobold, backendmode.LlamaSDCPP, backendmode.VLLM), "", "", "", ""),
	"vllm":                       meta(nil, "", "", SourceVLLMOnlineServing, SectionRuntime),
	"router_unload_policy":       meta(unloadpolicy.Triggers(), "", unloadpolicy.None, "", ""),
	"baseconfig":                 meta(nil, "config", "", SourceKoboldCPP, ""),
	"config":                     meta(nil, "config", "", SourceLlamaCPPServer, ""),
	"host":                       meta(nil, "", "127.0.0.1", SourceLlamaCPPServer, ""),
	"port":                       meta(nil, "", "5001", SourceLlamaCPPServer, ""),
	"quiet":                      meta(boolChoices(), "", "true", SourceKoboldCPP, ""),
	"launch":                     meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"showgui":                    meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"skiplauncher":               meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"admin":                      meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"autoswapmode":               meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"ssl":                        meta(nil, "", "", SourceKoboldCPP, ""),
	"nocertify":                  meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"remotetunnel":               meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"multiuser":                  legacyMeta(nil, "", "1", SourceKoboldCPP, ""),
	"queuelimit":                 meta(values("1", "2", "4", "10", "16", "32"), "", "10", SourceKoboldCPP, ""),
	"autoswapthreshold":          meta(values("0", "256", "1024", "4096"), "", "256", SourceKoboldCPP, ""),
	"paralleltotalcontext":       meta(values("0", "8192", "16384", "32768", "65536"), "", "0", SourceKoboldCPP, ""),
	"moe_cache_mib":              meta(values("0", "1024", "2048", "4096", "8192"), "", "0", SourceLlamaCPPServer, ""),
	"moe_cache_cpu_share":        meta(values("0", "0.25", "0.5", "1"), "", "0", SourceLlamaCPPServer, ""),
	"spec_draft_n_ubatch":        meta(values("0", "128", "256", "512"), "", "0", SourceLlamaCPPServer, ""),
	"spec_draft_sampling":        meta(values("greedy", "probabilistic"), "", "greedy", SourceLlamaCPPServer, ""),
	"shard":                      meta(nil, "llm", "", SourceLlamaCPPServer, ""),
	"media_allow_private_urls":   meta(boolChoices(), "", "false", SourceLlamaCPPServer, SectionEmbed),
	"sdflashattentionmode":       meta(values("auto", "on", "off", "auto,te=off", "off,diffusion=on"), "", "auto", SourceStableDiffusionCPP, ""),
	"sdconvdirectmode":           meta(values("auto", "on", "off", "auto,vae=off", "auto,diffusion=on,controlnet=on"), "", "auto", SourceStableDiffusionCPP, ""),
	"sdbatchedcfg":               meta(boolChoices(), "", "true", SourceStableDiffusionCPP, ""),
	"sdmaxpendingjobs":           meta(values("16", "64", "256"), "", "64", SourceStableDiffusionCPP, ""),
	"sdcompletedttlseconds":      meta(values("60", "600", "3600"), "", "600", SourceStableDiffusionCPP, ""),
	"multiplayer":                meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"websearch":                  meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"device":                     meta(values("none", "CPU", "CUDA0", "CUDA1", "CUDA0,CUDA1", "Vulkan0", "Vulkan1", "ROCm0", "MTL0"), "", "", SourceLlamaCPPServer, ""),
	"rpcmode":                    meta(values("disabled", "connect", "host"), "", "disabled", SourceKoboldCPP, ""),
	"model":                      meta(nil, "llm", "", SourceKoboldCPP, ""),
	"model_param":                meta(nil, "llm", "", SourceLlamaCPPServer, ""),
	"nomodel":                    meta(boolChoices(), "", "false", SourceKoboldCPP, ""),
	"contextsize":                meta(values("4096", "8192", "16384", "32768", "65536"), "", "4096", SourceKoboldCPP, ""),
	"threads":                    meta(values("-1", "1", "2", "4", "8", "16", "32"), "", "-1", SourceLlamaCPPServer, ""),
	"blasthreads":                meta(values("-1", "1", "2", "4", "8", "16", "32"), "", "-1", SourceLlamaCPPServer, ""),
	"batchsize":                  meta(values("-1", "16", "32", "64", "128", "256", "512", "1024", "2048", "4096"), "", "512", SourceLlamaCPPServer, ""),
	"gpulayers":                  meta(values("-1", "0", "99"), "", "-1", SourceLlamaCPPServer, ""),
	"splitmode":                  meta(values("none", "layer", "row", "tensor"), "", "layer", SourceLlamaCPPServer, ""),
	"tensor_split":               meta(nil, "", "", SourceLlamaCPPServer, ""),
	"maingpu":                    meta(nil, "", "-1", SourceKoboldCPP, ""),
	"usemmap":                    meta(boolChoices(), "", "true", SourceLlamaCPPServer, ""),
	"usemlock":                   meta(boolChoices(), "", "false", SourceLlamaCPPServer, ""),
	"usedirectio":                meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"load_mode":                  meta(catalog.LlamaLoadModes(), "", "auto", SourceLlamaCPPServer, ""),
	"lazy_mode":                  meta(values("on", "auto", "off"), "", "auto", SourceLlamaCPPServer, ""),
	"reasoning_preserve":         meta(boolChoices(), "", "true", SourceLlamaCPPServer, ""),
	"reasoning_effort":           meta(values("default", "minimal", "low", "medium", "high", "xhigh", "max"), "", "default", SourceLlamaCPPServer, ""),
	"decision_type":              decisionTypeMeta(),
	catalog.DecisionDefaultKey:   meta(boolChoices(), "", "false", "", ""),
	"n_cpu_ffn":                  meta(nil, "", "0", SourceLlamaCPPServer, ""),
	"kv_unified_per_slot":        meta(nil, "", "", SourceLlamaCPPServer, ""),
	"video_fps":                  meta(values("1", "2", "4", "8"), "", "4", SourceLlamaCPPServer, SectionEmbed),
	"video_timestamp_interval":   meta(values("1000", "5000", "10000"), "", "5000", SourceLlamaCPPServer, SectionEmbed),
	"quantkv":                    meta(values("f16", "bf16", "q8_0", "q5_1", "q4_0", "0", "1", "2", "3"), "", "f16", SourceKoboldCPP, ""),
	"cache_type_k":               meta(cacheTypeChoices(), "", "f16", SourceLlamaCPPServer, ""),
	"cache_type_v":               meta(cacheTypeChoices(), "", "f16", SourceLlamaCPPServer, ""),
	"usecuda":                    meta(nil, "", "", SourceKoboldCPP, ""),
	"usecublas":                  meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"usevulkan":                  meta(nil, "", "", SourceKoboldCPP, ""),
	"usecpu":                     meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"flashattention":             meta(boolChoices(), "", "false", SourceLlamaCPPServer, ""),
	"noflashattention":           meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"lowvram":                    meta(boolChoices(), "", "false", SourceKoboldCPP, ""),
	"no_op_offload":              meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"nommq":                      meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"autofit":                    meta(boolChoices(), "", "true", SourceLlamaCPPServer, ""),
	"lora":                       meta(nil, "lora", "", SourceLlamaCPPServer, ""),
	"draftmodel":                 meta(nil, "llm", "", SourceLlamaCPPServer, ""),
	"jinja":                      meta(boolChoices(), "", "", SourceLlamaCPPServer, ""),
	"jinja_tools":                meta(boolChoices(), "", "", SourceLlamaCPPServer, ""),
	jinjaPrecedenceKey:           meta(values(catalog.JinjaKwargsPrecedenceConfig, catalog.JinjaKwargsPrecedenceClient), "", catalog.JinjaKwargsPrecedenceConfig, "", ""),
	"jinjathink":                 meta(values("default", "none", "openai", "deepseek", "qwen"), "", "default", SourceKoboldCPP, ""),
	"mmproj":                     meta(nil, "multimodal", "", SourceLlamaCPPServer, SectionEmbed),
	"mmprojcpu":                  meta(boolChoices(), "", "false", SourceLlamaCPPServer, SectionEmbed),
	"mmproj_auto":                meta(boolChoices(), "", "", SourceLlamaCPPServer, SectionEmbed),
	"visionmaxres":               meta(values("512", "768", "1024", "1536", "2048"), "", "1024", SourceKoboldCPP, SectionEmbed),
	"visionmintokens":            meta(values("-1"), "", "-1", SourceLlamaCPPServer, SectionEmbed),
	"visionmaxtokens":            meta(values("-1"), "", "-1", SourceLlamaCPPServer, SectionEmbed),
	"embeddingsmodel":            meta(nil, "embeddings", "", SourceKoboldCPP, SectionEmbed),
	"embeddingsmaxctx":           meta(values("512", "1024", "2048", "4096", "8192"), "", "4096", SourceKoboldCPP, SectionEmbed),
	"embeddingsgpu":              meta(boolChoices(), "", "", SourceKoboldCPP, SectionEmbed),
	"run_embed_separate":         legacyMeta(boolChoices(), "", "false", "", SectionEmbed),
	catalog.RunSeparateKey:       meta(boolChoices(), "", "false", "", SectionRuntime),
	"pooling":                    meta(values("none", "mean", "cls", "last", "rank"), "", "", SourceLlamaCPPServer, SectionEmbed),
	"sdmodel":                    meta(nil, "image", "", SourceStableDiffusionCPP, ""),
	"sdupscaler":                 meta(nil, "upscaler", "", SourceStableDiffusionCPP, ""),
	"sdvae":                      meta(nil, "vae", "", SourceStableDiffusionCPP, ""),
	"sdvaeauto":                  meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"sdaudiovae":                 meta(nil, "vae", "", SourceKoboldCPP, ""),
	"sdt5xxl":                    meta(nil, "t5", "", SourceStableDiffusionCPP, ""),
	"sdclip1":                    meta(nil, "clip", "", SourceStableDiffusionCPP, ""),
	"sdclip2":                    meta(nil, "clip", "", SourceStableDiffusionCPP, ""),
	"sdclipl":                    meta(nil, "clip", "", SourceStableDiffusionCPP, ""),
	"sdclipg":                    meta(nil, "clip", "", SourceStableDiffusionCPP, ""),
	"sdphotomaker":               meta(nil, "image", "", SourceStableDiffusionCPP, ""),
	"sdlora":                     meta(nil, "lora", "", SourceStableDiffusionCPP, ""),
	"sdquant":                    meta(values("0", "1", "2"), "", "0", SourceKoboldCPP, ""),
	"sdtiledvae":                 meta(values("0", "512", "768", "1024"), "", "0", SourceStableDiffusionCPP, ""),
	"sdmaingpu":                  meta(values("0", "1", "2", "3", "main", "CPU"), "", "main", SourceKoboldCPP, ""),
	"sdvaedevice":                meta(values("0", "1", "2", "3", "main", "CPU"), "", "main", SourceKoboldCPP, ""),
	"sdclipdevice":               meta(values("0", "1", "2", "3", "main", "CPU"), "", "CPU", SourceKoboldCPP, ""),
	"sdflashattention":           meta(boolChoices(), "", "false", SourceStableDiffusionCPP, ""),
	"sdoffloadcpu":               meta(boolChoices(), "", "false", SourceStableDiffusionCPP, ""),
	"sdvaecpu":                   meta(boolChoices(), "", "", SourceStableDiffusionCPP, ""),
	"sdclipgpu":                  meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"sdthreads":                  meta(values("-1", "1", "2", "4", "8", "16", "32"), "", "-1", SourceStableDiffusionCPP, ""),
	"sdconvdirect":               meta(values("off", "full", "vaeonly"), "", "off", SourceKoboldCPP, ""),
	"sampling_method":            meta(samplingMethodChoices(), "", "euler", SourceStableDiffusionCPP, ""),
	"high_noise_sampling_method": legacyMeta(samplingMethodChoices(), "", "euler", SourceStableDiffusionCPP, ""),
	"scheduler":                  meta(schedulerChoices(), "", "", SourceStableDiffusionCPP, ""),
	"type":                       meta(values("f32", "f16", "q4_0", "q4_1", "q5_0", "q5_1", "q8_0", "q2_0", "q2_K", "q3_K", "q4_K", "f8_e4m3", "f8_e5m2"), "", "", SourceStableDiffusionCPP, ""),
	"rng":                        meta(values("std_default", "cuda", "cpu"), "", "", SourceStableDiffusionCPP, ""),
	"sampler_rng":                meta(values("std_default", "cuda", "cpu"), "", "", SourceStableDiffusionCPP, ""),
	"prediction":                 meta(values("eps", "v", "edm_v", "flow", "flux_flow", "sefi_flow", "minit2i_flow", "sensenova_u1_flow", "flux3_flow", "h3_av_flow", "ming_image_flow"), "", "", SourceStableDiffusionCPP, ""),
	"lora_apply_mode":            meta(values("auto", "immediately", "at_runtime"), "", "auto", SourceStableDiffusionCPP, ""),
	"cache_mode":                 meta(values("easycache", "ucache", "dbcache", "taylorseer", "cache-dit", "spectrum"), "", "", SourceStableDiffusionCPP, ""),
	"cache_option":               meta(nil, "", "", SourceStableDiffusionCPP, ""),
	"whispermodel":               meta(nil, "voice", "", SourceKoboldCPP, ""),
	"transcribemodel":            meta(nil, "voice", "", SourceKoboldCPP, ""),
	"transcribealigner":          meta(nil, "voice", "", SourceKoboldCPP, ""),
	"whispercpp_no_context":      legacyMeta(boolChoices(), "", "", SourceWhisperCPPServer, ""),
	"ttsmodel":                   meta(nil, "voice", "", SourceKoboldCPP, ""),
	"ttswavtokenizer":            meta(nil, "voice", "", SourceKoboldCPP, ""),
	"ttsdir":                     meta(nil, "voice", "", SourceKoboldCPP, ""),
	"ttsgpu":                     meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"ttsmaxlen":                  meta(values("1024", "4096", "8192", "16384"), "", "8192", SourceKoboldCPP, ""),
	"ttsthreads":                 meta(values("-1", "1", "2", "4", "8", "16", "32"), "", "-1", SourceKoboldCPP, ""),
	"musicllm":                   meta(nil, "music", "", SourceKoboldCPP, ""),
	"musicembeddings":            meta(nil, "music", "", SourceKoboldCPP, ""),
	"musicdiffusion":             meta(nil, "music", "", SourceKoboldCPP, ""),
	"musicvae":                   meta(nil, "music", "", SourceKoboldCPP, ""),
	"musiclowvram":               meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"parallelrequests":           meta(values("1", "2", "4", "8", "16"), "", "", SourceKoboldCPP, ""),
	"gendefaults":                meta(nil, "", "", SourceKoboldCPP, ""),
	"gendefaultsoverwrite":       meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"defaultgenamt":              meta(values("64", "128", "256", "512", "1024", "1536", "2048", "4096", "8192", "16384", "32768"), "", "1536", SourceKoboldCPP, ""),
	"genlimit":                   meta(values("0", "1", "2", "4", "8", "16"), "", "", SourceKoboldCPP, ""),
	"promptlimit":                meta(values("0", "1024", "4096", "8192", "16384"), "", "", SourceKoboldCPP, ""),
	"ratelimit":                  meta(values("0", "1", "2", "4", "8", "16"), "", "", SourceKoboldCPP, ""),
	"debugmode":                  meta(values("-1", "0", "1"), "", "0", SourceKoboldCPP, ""),
	"parallel":                   meta(values("1", "2", "4", "8", "16"), "", "1", SourceLlamaCPPServer, ""),
	"cont_batching":              meta(boolChoices(), "", "true", SourceLlamaCPPServer, ""),
	"ubatchsize":                 meta(values("128", "256", "512", "1024", "2048"), "", "512", SourceLlamaCPPServer, ""),
	"cache_ram":                  meta(values("-1", "0", "2048", "4096", "8192", "16384"), "", "8192", SourceLlamaCPPServer, ""),
	"ctx_checkpoints":            meta(values("0", "8", "16", "32", "64"), "", "32", SourceLlamaCPPServer, ""),
	"kv_unified":                 meta(boolChoices(), "", "", SourceLlamaCPPServer, ""),
	"cache_idle_slots":           meta(boolChoices(), "", "true", SourceLlamaCPPServer, ""),
	"swa_full":                   meta(boolChoices(), "", "false", SourceLlamaCPPServer, ""),
	"reasoningeffort":            meta(values("default", "none", "low", "medium", "high", "xhigh"), "", "default", SourceKoboldCPP, ""),
	"usemtp":                     meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"swapadding":                 meta(values("0", "1", "2", "4", "8", "16"), "", "", SourceKoboldCPP, ""),
	"useswa":                     meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"noswa":                      meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"smartcache":                 meta(nil, "", "0", SourceKoboldCPP, ""),
	"smartcontext":               meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"contbatch":                  meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"pipelineparallel":           meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"nopipelineparallel":         meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"chatcompletionsadapter":     meta(nil, "", "", SourceKoboldCPP, ""),
	"moecpu":                     meta(nil, "", "0", SourceKoboldCPP, ""),
	"ffncpu":                     meta(nil, "", "0", SourceKoboldCPP, ""),
	"moeexperts":                 meta(values("0", "1", "2", "4", "8", "16"), "", "", SourceKoboldCPP, ""),
	"nobostoken":                 meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"spec_type":                  meta(values("none", "draft-simple", "draft-eagle3", "draft-mtp", "draft-dflash", "draft-dspark", "draft-dflash2", "draft-lilicorr", "ngram-simple", "ngram-map-k", "ngram-map-k4v", "ngram-mod", "ngram-cache"), "", "none", SourceLlamaCPPServer, ""),
	"spec_draft_type_k":          meta(cacheTypeChoices(), "", "f16", SourceLlamaCPPServer, ""),
	"spec_draft_type_v":          meta(cacheTypeChoices(), "", "f16", SourceLlamaCPPServer, ""),
	"spec_draft_p_min":           meta(nil, "", "", SourceLlamaCPPServer, ""),
	"api_key_file":               meta(nil, "", "", SourceLlamaCPPServer, SectionRuntime),
	"log_prompts_dir":            meta(nil, "", "", SourceLlamaCPPServer, SectionRuntime),
	"agent":                      meta(boolChoices(), "", "false", SourceLlamaCPPServer, SectionRuntime),
	"ui_agent":                   meta(boolChoices(), "", "false", SourceLlamaCPPServer, SectionRuntime),
	"models_dir":                 meta(nil, "", "", SourceLlamaCPPServer, SectionRuntime),
	"models_preset":              meta(nil, "", "", SourceLlamaCPPServer, SectionRuntime),
	"models_max":                 meta(values("0", "1", "2", "4", "8"), "", "4", SourceLlamaCPPServer, SectionRuntime),
	"models_autoload":            meta(boolChoices(), "", "true", SourceLlamaCPPServer, SectionRuntime),
	"sse_ping_interval":          meta(nil, "", "", SourceLlamaCPPServer, SectionRuntime),
	"sddiffusionmodel":           meta(nil, "image", "", SourceStableDiffusionCPP, ""),
	"sdhighnoisediffusionmodel":  meta(nil, "image", "", SourceStableDiffusionCPP, ""),
	"sdunconddiffusionmodel":     meta(nil, "image", "", SourceStableDiffusionCPP, ""),
	"sdllm":                      meta(nil, "llm", "", SourceStableDiffusionCPP, ""),
	"sdllmvision":                meta(nil, "multimodal", "", SourceStableDiffusionCPP, ""),
	"sdtokenizer":                meta(nil, "tokenizer", "", SourceStableDiffusionCPP, ""),
	"sdaudioencoder":             meta(nil, "audio_encoder", "", SourceStableDiffusionCPP, ""),
	"sdclipvision":               meta(nil, "clip", "", SourceStableDiffusionCPP, ""),
	"sdipadapter":                legacyMeta(nil, "ip_adapter", "", SourceStableDiffusionCPP, ""),
	"sdmotionmodule":             legacyMeta(nil, "motion", "", SourceStableDiffusionCPP, ""),
	"sdembeddingsconnectors":     meta(nil, "embeddings", "", SourceStableDiffusionCPP, ""),
	"sdcontrolnet":               meta(nil, "image", "", SourceStableDiffusionCPP, ""),
	"sdpulidweights":             legacyMeta(nil, "image", "", SourceStableDiffusionCPP, ""),
	"sdpulididembedding":         legacyMeta(nil, "image", "", SourceStableDiffusionCPP, ""),
	"sdpulididweight":            legacyMeta(values("0", "0.5", "1"), "", "", SourceStableDiffusionCPP, ""),
	"sdloramodeldir":             meta(nil, "lora", "", SourceStableDiffusionCPP, ""),
	"sdhiresupscalersdir":        meta(nil, "upscaler", "", SourceStableDiffusionCPP, ""),
	"sddiffusionflashattention":  legacyMeta(boolChoices(), "", "false", SourceStableDiffusionCPP, ""),
	"sddiffusionconvdirect":      legacyMeta(boolChoices(), "", "false", SourceStableDiffusionCPP, ""),
	"sdvaeconvdirect":            legacyMeta(boolChoices(), "", "false", SourceStableDiffusionCPP, ""),
	"sdvramlimit":                meta(values("0", "4096", "8192", "12288", "16384", "24576"), "", "", SourceKoboldCPP, ""),
	"sdclamped":                  meta(nil, "", "0", SourceKoboldCPP, ""),
	"sdclampedsoft":              meta(nil, "", "0", SourceKoboldCPP, ""),
	"enableguidance":             meta(boolChoices(), "", "", SourceKoboldCPP, ""),
	"sdgendefaults":              meta(nil, "", "", SourceKoboldCPP, ""),
	"sdconfig":                   meta(nil, "config", "", SourceKoboldCPP, ""),
	"sdbackend":                  meta(nil, "", "", SourceStableDiffusionCPP, ""),
	"sdparamsbackend":            meta(nil, "", "", SourceStableDiffusionCPP, ""),
	"sdrpcservers":               meta(nil, "", "", SourceStableDiffusionCPP, ""),
	"sdmaxvram":                  meta(values("0", "4", "6", "8", "12", "16", "24", "cuda0=6,vulkan0=4"), "", "", SourceStableDiffusionCPP, ""),
	"sdmaxram":                   meta(values("0", "8", "16", "32", "64"), "", "", SourceStableDiffusionCPP, ""),
	"sdlineartype":               meta(values("auto", "i8", "raw", "dit=i8", "i8,te=raw"), "", "auto", SourceStableDiffusionCPP, ""),
	"sdweightresidencyttl":       meta(values("-1", "0", "60", "300", "900"), "", "-1", SourceStableDiffusionCPP, ""),
	"sdeagerload":                meta(boolChoices(), "", "false", SourceStableDiffusionCPP, ""),
	"sdstreamlayers":             legacyMeta(boolChoices(), "", "", SourceStableDiffusionCPP, ""),
	"sdstreaming":                legacyMeta(boolChoices(), "", "", SourceStableDiffusionCPP, ""),
	"sdautofit":                  meta(boolChoices(), "", "true", SourceStableDiffusionCPP, ""),
	"sdconditioningcachesize":    meta(values("0", "4", "8", "16"), "", "4", SourceStableDiffusionCPP, ""),
	"sddisableprefetch":          meta(boolChoices(), "", "false", SourceStableDiffusionCPP, ""),
	"sddisablesegmentedcompute":  meta(boolChoices(), "", "false", SourceStableDiffusionCPP, ""),
	"sdsageattention":            meta(boolChoices(), "", "false", SourceStableDiffusionCPP, ""),
	"sdlinearscale":              meta(values("0", "1"), "", "0", SourceStableDiffusionCPP, ""),
	"sdattnscale":                meta(values("0", "1"), "", "0", SourceStableDiffusionCPP, ""),
	"sdloglevel":                 meta(values("debug", "verbose", "info", "warn", "error"), "", "info", SourceStableDiffusionCPP, ""),
	"sdmodelargs":                meta(values("qwen_image_2_1_prefix_cache=false", "qwen_image_zero_cond_t=true", "chroma_use_dit_mask=false"), "", "", SourceStableDiffusionCPP, ""),
	"sdextrasampleargs":          meta(values("noise_sampler=brownian_tree", "noise_sampler=iid", "uniform=true"), "", "", SourceStableDiffusionCPP, ""),
	"sdextratilingargs":          meta(values("temporal_tile_frames=4,temporal_tile_overlap=1"), "", "", SourceStableDiffusionCPP, ""),
	"sdimagepreprocess":          legacyMeta(nil, "", "", SourceStableDiffusionCPP, ""),
	"sdsplitmode":                meta(values("none", "layer"), "", "", SourceStableDiffusionCPP, ""),
	"sdcircular":                 meta(boolChoices(), "", "", SourceStableDiffusionCPP, ""),
	"sdcircularx":                meta(boolChoices(), "", "", SourceStableDiffusionCPP, ""),
	"sdcirculary":                meta(boolChoices(), "", "", SourceStableDiffusionCPP, ""),
	"sdtensortyperules":          meta(nil, "", "", SourceStableDiffusionCPP, ""),
	"sdvaeformat":                meta(nil, "vae", "", SourceStableDiffusionCPP, ""),
	"talkermodel":                meta(nil, "voice", "", SourceLlamaCPPServer, SectionVoice),
	"code2wavmodel":              meta(nil, "voice", "", SourceLlamaCPPServer, SectionVoice),
	"realtime":                   meta(boolChoices(), "", "false", SourceLlamaCPPServer, SectionVoice),
}

func meta(choices []string, modelRole string, defaultValue string, source string, section string) optionMetadata {
	return optionMetadata{
		choices:      choices,
		modelRole:    modelRole,
		defaultValue: defaultValue,
		source:       source,
		section:      section,
	}
}

func legacyMeta(choices []string, modelRole string, defaultValue string, source string, section string) optionMetadata {
	metadata := meta(choices, modelRole, defaultValue, source, section)
	metadata.legacy = true
	return metadata
}

func defaultSection(lane string) string {
	switch lane {
	case LaneText:
		return SectionLLM
	case LaneImage:
		return SectionImage
	case LaneEmbeddings, LaneMultimodal:
		return SectionEmbed
	case LaneVoice:
		return SectionVoice
	case LaneMusic:
		return SectionMusic
	case LaneRuntime:
		return SectionRuntime
	default:
		return SectionOther
	}
}

func defaultSource(backends []string) string {
	for _, backend := range backends {
		switch backend {
		case "kobold":
			return SourceKoboldCPP
		case "llama_sdcpp":
			return SourceLlamaCPPServer
		case "vllm":
			return SourceVLLMOnlineServing
		}
	}
	return ""
}

func boolChoices() []string {
	return values("true", "false")
}

func cacheTypeChoices() []string {
	return values("f32", "f16", "bf16", "q8_0", "q4_0", "q4_1", "iq4_nl", "q5_0", "q5_1")
}

func samplingMethodChoices() []string {
	return values("euler", "euler_a", "heun", "dpm2", "dpm++2s_a", "dpm++2m", "dpm++2m_sde", "dpm++2m_sde_bt", "dpm++2mv2", "ipndm", "ipndm_v", "lcm", "ddim_trailing", "tcd", "res_multistep", "res_2s", "er_sde", "euler_cfg_pp", "euler_a_cfg_pp", "euler_ge", "lms")
}

func schedulerChoices() []string {
	return values("discrete", "karras", "exponential", "ays", "gits", "smoothstep", "sgm_uniform", "simple", "kl_optimal", "lcm", "bong_tangent", "ltx2", "logit_normal", "flux2", "flux", "beta", "llada_image")
}

func values(items ...string) []string {
	return append([]string{}, items...)
}

func titleFromKey(key string) string {
	key = strings.ReplaceAll(key, "_", " ")
	key = strings.ReplaceAll(key, "-", " ")
	parts := strings.Fields(key)
	for index, part := range parts {
		if part == "" {
			continue
		}
		parts[index] = strings.ToUpper(part[:1]) + part[1:]
	}
	if len(parts) == 0 {
		return key
	}
	return strings.Join(parts, " ")
}

func cloneRaw(value json.RawMessage) json.RawMessage {
	if value == nil {
		return nil
	}
	cloned := make(json.RawMessage, len(value))
	copy(cloned, value)
	return cloned
}
