# Cook Backend Options

The Cook interface builds `.kcpps` configurations from the option catalog maintained in [`internal/cook/options.go`](https://github.com/derijans/tensors-router/blob/main/internal/cook/options.go).

That catalog is the source of truth for field names, input types, backend ownership, native argument mappings, defaults, choices, legacy status, and model-file roles. This page describes how the catalog is organized without duplicating every volatile backend choice.

## Editing behavior

- Every field accepts a custom value even when the interface provides choices.
- Unknown observed keys remain editable under Other.
- Missing, null, and empty values are ignored when comparison colors are calculated.
- Model path fields use node inventory filtered by the field's model role.
- Preview validates the selected node, backend family, model components, and option types before a configuration is written.
- Apply writes normal `.kcpps` files to one node or a master recipe when components span nodes.

## Router-owned fields

### `backend_mode`

Selects `kobold`, `llama_sdcpp`, or `vllm` for the generated configuration. When omitted, the node's configured backend family is used.

vLLM configurations use the typed nested `vllm` section documented in [vLLM](vLLM#model-configuration). Quick cook shows its values as separate rows. In Advanced cook, edit it as JSON in the `vllm` option. Snapshot identity, runner, task, served names, static adapters, common settings, and ordered `serve_args` remain grouped so router-owned flags cannot be confused with upstream serving choices.

### `router_unload_policy`

A set of unload triggers, entered as one value or several. Each entry is `none`, `all`, a lane (`text`, `image`, `embeddings`, `voice`, `music`), a backend family (`family:kobold`, `family:llama_sdcpp`, `family:vllm`), or `config:<model-id>`. `none` and `all` cannot be combined with anything else. The router applies the matching triggers before loading a different configuration. See [Model Configs and Routing](Model-Configs-and-Routing#load-and-unload).

### `router_jinja_kwargs_precedence`

Accepts `config` or `client`. It controls which value wins when configured `jinja_kwargs` are merged into request `chat_template_kwargs`.

## Runtime options

Runtime fields cover:

- configuration inheritance and side files
- managed host and port values
- launcher and administration behavior
- request concurrency and limits, including KoboldCpp `queuelimit` (`multiuser` is legacy: KoboldCpp `v1.123.1` ignores it) and `autoswapthreshold`
- logging and debugging
- RPC and device selection
- llama.cpp model presets and autoload settings
- sandboxed tool execution (`tools_runtime`, llama.cpp only)

The router owns managed backend host and port arguments. Cooked values cannot bypass the loopback validation applied when a backend manager is created.

`agent` and `agentload` are llama.cpp-only. KoboldCpp `v1.122.1` and newer open an agent terminal and raise the context to 32768 for them, so the cook rejects them for `kobold` and the router refuses to load a hand-written KoboldCpp config that sets them.

`ui_agent` (llama.cpp b12726 and newer) turns on Llama Chat agent mode with browser-side tools only. Unlike `agent`, it runs nothing on the server.

## Text options

Text fields cover:

- model and draft-model paths
- CPU threads, batch sizes, and context size
- GPU layers, main device, and tensor splitting, and `no_op_offload` (`--no-op-offload`, both backends), which stops host tensor operations from being offloaded to the GPU; it works around Inkling 2 corruption with partial CUDA offload
- model loading mode (`load_mode`: auto, none, mmap, mlock, mmap+mlock, dio), lazy tensor reads, and automatic fitting
- dense FFN and MoE expert CPU placement (`n_cpu_ffn`, KoboldCpp `ffncpu` and `moecpu`), and a GPU cache for CPU-resident MoE experts (`moe_cache_mib` on both backends, `moe_cache_cpu_share` on llama.cpp)
- extra GGUF shards of the model (`shard`, llama.cpp), hashed and transferred like other model files
- KV cache types, unified cache behavior, per-slot context limits, and KoboldCpp `paralleltotalcontext`
- speculative decoding (`spec_type`, including DFlash, DFlash2, DSpark and LiliCorr drafts, plus `spec_draft_n_ubatch` and `spec_draft_sampling`) and prompt caching
- LoRA files and multipliers
- Jinja templates, thinking behavior, and kwargs
- parallel request and continuous batching settings
- model metadata and tensor overrides
- reasoning effort (llama.cpp only)
- decision model type (`decision_type`, llama.cpp and vLLM): `auto` (the default) reads `<general.architecture>.decision.type` from the GGUF, or the snapshot architecture for vLLM, `none` turns decision support off, and the 17 upstream types (`openjev`, `lev`, `kev`, `nimble`, `laya`, `clef`, `pplx-decider`, `vllm-decision2`, `vllm-d3`, `lfm2-d1`, `lfm2-d1-omni`, `granite-switch`, `h2o-lightning`, `openbmb-minicpm-ocr-jev`, `lfm3-d1`, `lfm3-d1-omni`, `cloudflare-clef-omni`) force one on llama.cpp, and the vLLM ids (`next-token`, `liquid`, `diffusion-canvas`, `joint-schema`, `clef-flash`, `d3`) force one on vLLM; a value outside the group backend's list fails validation with `unknown_decision_type`
- default decision model (`router_decision_default`, **Default Decision Model**, llama.cpp and vLLM): `true` makes this config the one that `POST /v1/systemone` without `model` uses; omitted values default to `false`. The router reads it and never passes it to the backend. The cook warns with `decision_default_without_decision_model` when the group has no decision model, and the WebUI model list shows which marked config wins when several are marked

KoboldCpp has no decision API. The cook rejects a KoboldCpp group whose text model is a decision model that does not generate text (`kobold_decision_model_unsupported`); cook it with `backend_mode: llama_sdcpp` instead. `granite-switch` models still cook for KoboldCpp as plain chat models.

Some fields apply only to KoboldCpp or only to `llama-server`. The catalog records that backend ownership and the WebUI filters incompatible choices.

## MCP

`mcp_servers` is an embedded JSON array and `mcp_enabled` selects whether its generated backend artifact is active. Each entry has a unique nonempty `name` and an object `definition`. Stdio definitions use `command`, optional string-array `args`, and optional string-valued `env`. KoboldCpp also accepts HTTP(S) `url` definitions with string-valued `headers`. Legacy `mcpfile` paths are rejected.

The generated file is never a portable field. Literal environment values and headers in `mcp_servers` are portable by design, so export or share only configurations whose secrets are intended to travel.

## Multimodal and embedding options

These fields cover:

- multimodal projector paths, projector placement, and projector device selection
- `media_allow_private_urls` (llama.cpp), which lets media URLs point at local or private addresses; it stays off by default because it opens server-side requests to the private network
- vision resolution and token limits
- video input frame rate and timestamp interval; the router supplies its own ffmpeg directory to llama-server
- embedding model paths and context size
- embedding GPU placement
- `router_run_separate` (**Run Separately**) for resident, independently managed processes: the embedding component on KoboldCpp and llama.cpp, the whole config for a llama.cpp decision model, and the pooling runtime for a vLLM `runner: pooling` model; omitted values default to `false`. The cook warns with `run_separate_has_no_effect` when a KoboldCpp or llama.cpp config has neither an embedding model nor a decision model, and with `run_separate_decision_ignored_on_kobold` for a KoboldCpp decision model. See [Separate runtimes](Backends#separate-runtimes)
- `run_embed_separate`, the legacy name of `router_run_separate`, still works and is marked legacy. The cook warns with `run_embed_separate_deprecated`, and saving the config writes `router_run_separate` in its place. The rewrite changes the config hash, so save every replica of the config on every node; replicas whose hashes differ get a numeric suffix on their public ID (see [Model identity](Cluster-Routing#model-identity))
- pooling behavior

The selected model files must be present on the node that will run the generated configuration.

## Image and video options

Image fields cover:

- diffusion, VAE, audio VAE, audio encoder, tokenizer, encoder, vision, ControlNet, PhotoMaker (KoboldCpp), and upscaler files
- LoRA files and model directories
- image threads, device placement, offload, VRAM limits, automatic fitting, prefetch, and segmented compute
- quantization, tensor types, and tensor rules
- attention (including SageAttention), linear and attention scale overrides, convolution, tiling, and circular padding
- stable-diffusion.cpp compute modes: `sdflashattentionmode` (`--flash-attn`) and `sdconvdirectmode` (`--conv-direct`) take `on`, `off`, `auto` or per-module assignments such as `auto,vae=off`, and win over the legacy booleans `sdflashattention`, `sddiffusionflashattention`, `sddiffusionconvdirect` and `sdvaeconvdirect`, which still map to the matching mode; `sdbatchedcfg` sets `--batched-cfg`
- sd-server job queue limits (`sdmaxpendingjobs`, `sdcompletedttlseconds`)
- conditioning cache size, model arguments, extra sampler and tiling arguments, and log level
- linear type (`sdlineartype`), host RAM budget (`sdmaxram`, GiB), VRAM budget (`sdmaxvram`, GiB), eager loading (`sdeagerload`) and idle weight release (`sdweightresidencyttl`, seconds)
- sampling methods, schedulers, RNG, prediction types, and cache modes
- stable-diffusion.cpp backend, parameter backend, and RPC settings

The catalog marks legacy options separately so existing configurations remain editable without presenting them as the preferred interface.

## Voice and music options

Voice fields cover transcription models, speech models, tokenizers, directories, thread counts, GPU placement, talker models, and waveform decoders. On `llama_sdcpp`, `ttsmodel` with `ttswavtokenizer` (the speech model's codec mmproj) loads llama-server text-to-speech; `talkermodel` and `code2wavmodel` are KoboldCpp-only. On `llama_sdcpp`, `realtime` opens `/v1/realtime` sessions on the text runtime; it needs `mmproj` set to an audio mmproj with a streaming encoder, and the cook rejects it without one (`llama_realtime_needs_mmproj`).

KoboldCpp also reads `transcribemodel` (it wins over `whispermodel`) and `transcribealigner` for word timestamps; both are KoboldCpp-only cook options, and the cook rejects an aligner without a transcription model (`kobold_transcribe_aligner_requires_model`) and different `whispermodel` and `transcribemodel` values (`kobold_transcription_model_conflict`). `ttsmaxlen` counts words from KoboldCpp v1.125.1.

Shared Whisper fields include `whispermodel`, `threads`, `maingpu`, `flashattention`, and compatible CPU controls. Native server options use `whispercpp_*`, including processors, timing and segment limits, decoding thresholds, language and prompt, translation and diarization, output controls, OpenVINO and DTW, suppression, language probabilities, and the complete VAD group. `whispercpp_vad_model` is a portable asset field.

Every llama-only option also has a canonical `llama_*` spelling. Existing unprefixed keys remain supported, and the canonical value takes precedence.

Music fields cover the language model, embedding model, diffusion model, VAE, and low-memory behavior.

Backend capabilities determine whether a cooked voice or music configuration can be loaded.

## Source references

- [KoboldCpp source](https://github.com/LostRuins/koboldcpp/blob/concedo/koboldcpp.py)
- [KoboldCpp Wiki](https://github.com/LostRuins/koboldcpp/wiki)
- [llama.cpp server documentation](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md)
- [stable-diffusion.cpp server documentation](https://github.com/leejet/stable-diffusion.cpp/blob/master/examples/server/README.md)
- [stable-diffusion.cpp CLI documentation](https://github.com/leejet/stable-diffusion.cpp/blob/master/examples/cli/README.md)
- [whisper.cpp server documentation](https://github.com/ggml-org/whisper.cpp/blob/master/examples/server/README.md)

When upstream introduces or removes a backend option, update the catalog and its focused tests first. The WebUI and this page should describe the resulting catalog rather than maintain a separate option list.
