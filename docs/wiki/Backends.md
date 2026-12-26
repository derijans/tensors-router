# Backends

The router supports three backend families. `backend.mode` selects the default. A `.kcpps` file can set `backend_mode` to select a different family for that model.

Valid values are `kobold`, `llama_sdcpp`, and `vllm`.

## KoboldCpp

`kobold` mode manages one [KoboldCpp](https://github.com/LostRuins/koboldcpp) process.

At router startup, the process starts in no-model mode when `kobold.no_model` is enabled. Model selection reloads the complete `.kcpps` file through the backend administration interface. Text, image, embedding, voice, and music requests share that process and its model gate.

Configs that run separately (see [Separate runtimes](#separate-runtimes)) are the exception: their requests lazily start a second KoboldCpp process on a router-allocated loopback port. An embeddings-lane config is hosted `--nomodel` with a private role-specific runtime configuration written below the model configuration directory, so the primary process never receives embedding fields and the embedding process receives no unrelated model components.

## Separate runtimes

A config runs separately when its `.kcpps` sets `router_run_separate: true`, or when it is marked **Separate** in the WebUI. A separately running part of a config gets its own resident backend process from a pooled set, with its own model gate. It stays loaded across other configs' loads and switches unless its own `router_unload_policy` names them.

What `router_run_separate: true` moves into its own process depends on the capability:

| Capability | Backend | What runs separately |
|---|---|---|
| Embeddings | kobold, `llama_sdcpp` | The `embeddingsmodel` component, in its own embeddings process. Text and other requests of the config stay on the shared runtime. |
| Decision | `llama_sdcpp` | The whole config, in one resident `llama-server`. `granite-switch` chat requests go to the same process. |
| Embeddings or decision | `vllm`, `runner: pooling` | The model stays on the vLLM pooling runtime instead of sharing the generation runtime. See [vLLM companion backend](#vllm-companion-backend). |
| Decision | `vllm`, generation runner | Not supported. The model list marks the config as failed. |
| Decision | kobold | Ignored. KoboldCpp has no decision API. The cook shows a warning. |

The legacy key `run_embed_separate: true` is an exact alias of `router_run_separate: true`. A legacy decision config with that key therefore also gets a resident decision process.

The WebUI **Separate** setting is stored per node in the model-state database; `.kcpps` files are not rewritten. When present, it replaces the file's value on that node. It is one switch for the whole config: every lane of the config that can be pooled runs separately, not only embeddings and decisions. On `llama_sdcpp`, image, voice and music configs are never pooled: the router refuses the setting for them, and the WebUI hides the button.

- The pool holds one entry per config and process kind. A config with a separate embeddings component and a resident decision process has two entries.
- The pool is capped by `limits.separate_runtimes` (default 5). When it is full, the least-recently-used entry that is not being started or loaded is unloaded and its port returned to the allocator, including an entry whose triggers say "do not unload".
- Each separate config carries its own `router_unload_policy` trigger set, which decides which loads elsewhere evict it. `none` means no trigger evicts it (it can still be evicted by pool pressure). Pool runtimes are never evicted by another config's `router_unload_policy`.
- A resident entry is unloaded only by its own unload triggers, the pool cap, [idle unload](Model-Configs-and-Routing#idle-unload), an explicit unload, or router shutdown. Shared-runtime loads, config switches and backend-family switches leave it loaded.
- Placement (CPU vs GPU) stays whatever the `.kcpps` says; the setting only decides process isolation.
- Each entry appears in the Nodes tab as a `<mode>-separate-<kind>-<id>-<hash>` runtime and is individually unloadable. `<kind>` is `embeddings_component` or `whole_config`.
- Every separate `llama-server` or KoboldCpp process has its own CUDA context, which costs VRAM even for a small model. Place small decision and embedding models on the CPU when GPU memory is tight.

`kobold.embeddings_backend_url` and `llama.embeddings_backend_url` are deprecated: an embeddings config now joins this pool on a router-allocated port. A pinned value still loads but logs a deprecation warning.

A configuration switch waits for active requests using the current configuration to finish. Requests that use the same active configuration can run together.

KoboldCpp must provide:

- administration mode with configuration reload and unload support
- the requested text, image, embedding, voice, or music endpoint
- `chat_template_kwargs` support when Jinja kwargs profiles are used

The router removes the backend's router-mode argument because model selection is handled by `tensors-router`.

## Native split backends

`llama_sdcpp` mode manages three independent processes:

- [llama.cpp](https://github.com/ggml-org/llama.cpp) `llama-server` for text, embeddings, and multimodal input
- [stable-diffusion.cpp](https://github.com/leejet/stable-diffusion.cpp) `sd-server` for image and video routes
- [whisper.cpp](https://github.com/ggml-org/whisper.cpp) `whisper-server` for transcription and translation

For `llama_sdcpp`, `router_run_separate: true` (or the WebUI Separate toggle) sends embedding requests to an on-demand `llama-server` from the [separate-runtime pool](#separate-runtimes) on a router-allocated port. A decision config with the field runs whole in its own resident `llama-server` from the same pool. For the embeddings process, CPU configurations force `--device none` and zero GPU layers; GPU configurations fully offload the embedding model and inherit configured device placement.

All processes start lazily and drain independently. Transcription uses the Whisper runtime. Text-to-speech runs in the `llama-server` text runtime (llama.cpp `b12238` or newer): a config with `ttsmodel` (the speech model, such as Qwen3-TTS) and `ttswavtokenizer` (its codec mmproj) loads as `--model ttsmodel --mmproj ttswavtokenizer`, and `POST /v1/audio/speech` is forwarded to it. Loading a speech config replaces the loaded text model like any other text config switch. llama-server needs the llama.cpp conversions of the speech model and its mmproj (for example `ggml-org/Qwen3-TTS-12Hz-1.7B-Base-GGUF`); KoboldCpp's Qwen3-TTS files use a different layout and fail with `unknown model architecture: 'qwen3-tts'`. A speech config cannot also carry a text model or a vision `mmproj`. `talkermodel` and `code2wavmodel` stay rejected, because llama.cpp removed `--model-talker` and `--model-vocoder`.

The router answers `404 not_found` for sd-server's model-management endpoints (`/sdcpp/v1/models/*`, `/sdcpp/v1/model-files`, `/sdcpp/v1/recipes`), the DGL editor and jobs (`/sdcpp/v1/dgl/*`), media view (`/sdcpp/v1/view`) and the removed `/sdcpp/v1/upscale`, both directly and through the sd-server WebUI proxy. Loading and unloading models there would change runtime state without the router knowing, DGL scripts read files and load models outside the router's accounting, and media view serves files from the router's working directory. The sd-server WebUI's DGL editor and media previews do not work behind the router.

The router removes a `model` field from sd-server `img_gen` and `vid_gen` bodies before forwarding and refuses non-string values with `400`; sd-server (master-1121 and newer) expects a model selection object there, and model choice belongs to the router. sd-server (master-1121 and newer) loads weights at the first job, not at startup. The router launches sd-server with `--no-media-view` and a per-launch API key file, so sd-server's loopback port refuses requests that do not come from the router (needs master-1133).

The selected binaries must expose the endpoints requested by clients. `sd-server` does not implement the ComfyUI queue and history endpoints recognized by the router; the router answers those itself for video-producing workflows only, using `sd-server`'s or KoboldCpp's native video generation underneath. See [API Reference](API-Reference).

`sd-server`'s and KoboldCpp's video output is never MP4: `sd-server` emits WebM, animated WebP, or MJPG-AVI, and KoboldCpp emits GIF or MJPG-AVI. The router's ComfyUI video emulation transcodes every finished job to H.264/AAC MP4 with ffmpeg, which must be reachable via `ffmpeg.binary_path` or `PATH`. ffmpeg is also used to convert non-WAV transcription input on the buffered whisper request path. Missing ffmpeg is not a startup failure; it fails only the requests that need it. See [Deployment](Deployment).

## vLLM companion backend

`vllm` mode uses three lazy runtimes for generation, pooling, and speech. A separate resident `tensor-router-vllm` companion manages signed runtime initialization, isolated Python environments, vLLM processes, health, logs, restart, and unload. Python and vLLM never enter the router executable or Go dependency graph.

Only a `runner: pooling` config with `router_run_separate: true` uses the pooling runtime; other pooling configs share the generation runtime. Each node has one pooling runtime, so loading another such config replaces the one loaded there. Another config's `router_unload_policy` never unloads the pooling runtime, and the memory-fit estimate does not count it as freed. Its own idle unload, an explicit unload of the `embeddings` target, and shutdown still unload it.

Initialization occurs only after an explicit administrator action. Model loading remains offline and cannot install packages or download snapshots. See [vLLM](vLLM) for supported platforms, profiles, `.kcpps` fields, endpoint boundaries, and release gates.

## `.kcpps` mapping

The router reads `.kcpps` files for every backend family.

For KoboldCpp, it passes the complete configuration to the administration endpoint.

For `llama-server`, it maps text model paths, multimodal projector paths, context and batch sizes, thread counts, GPU offload, device splitting, memory settings, KV cache types, and supported vision limits to server arguments.

For `sd-server`, it maps diffusion model components, VAE and text encoder paths, LoRA settings, thread counts, device selection, offload settings, quantization, tiling, sampling, scheduler, and supported video settings to server arguments.

For `whisper-server`, shared fields map the model, threads, device, flash attention, and CPU controls. Native options use the `whispercpp_*` prefix. Existing llama-only unprefixed fields remain aliases; canonical `llama_*` fields win when both are present.

Backend-specific `extra_args` are appended after mapped arguments. Use them only for options that are accepted by the selected executable. Host and port overrides are rejected because managed backends must stay on their router-assigned loopback listeners, whether that address is pinned by configuration or allocated by the router at startup.

See [Cook Backend Options](Cook-Backend-Options) for the editable option catalog.

## MCP

An active embedded MCP configuration is passed to `llama-server` with `--mcp-servers-config`.

For KoboldCpp, the router creates a private `.router-mcp/<config>.kcpps` overlay inside the admin configuration jail and reloads the real configuration with that overlay as its base configuration.

Neither backend receives an MCP path embedded in the source `.kcpps`.

## Downloads and updates

There are two ways to manage the backend binaries of a node:

| | From `config.yaml` (default) | From the Backends tab |
| --- | --- | --- |
| Turned on by | Nothing to do | An admin, per node. See [Backend Runtimes](Backend-Runtimes) |
| Installs | At router start with `updates.enabled: true`, or with `tensors-router download` | With a click, while the router runs |
| Files | Replaced at `binary_path` | Every version in its own folder, earlier versions stay available |
| GPU builds that the signed feed does not have | Not available | From the official GitHub release, after a confirmation |

The rest of this section describes the first way. While the second one is on, the `updates.*` sources in `config.yaml` are not used and `tensors-router download` refuses to run.

Run the configured backend download operation with:

```sh
./tensors-router download --config config.yaml
```

Kobold mode resolves the KoboldCpp update source. Split mode resolves llama.cpp, stable-diffusion.cpp, and whisper.cpp sources.

Each source can use a direct HTTPS binary URL or a GitHub repository URL with an asset glob. Direct binaries, `.zip`, `.tar.gz`, and `.tgz` payloads are supported. Archive contents are extracted into the backend folder, so `binary_path` must identify the executable inside the extracted layout.

Every payload is verified by SHA-256 before installation, and a payload without a checksum is rejected. A direct URL requires the matching `updates.*_sha256` setting. A GitHub repository source is resolved only through the signed update feed, which fixes the release, size, and SHA-256 of each payload; the digests GitHub publishes for release assets are not used. See [Trusted Updates](Trusted-Updates). For an archive, the checksum covers the downloaded archive.

Without an asset glob, the router picks the build for the node's operating system, CPU type, and GPU. A CUDA build is chosen only when it is not newer than the CUDA version the driver reports, and it is installed together with its CUDA runtime archive when the project ships one. A ROCm build must have the same major version as the installed ROCm. When the feed has no build that fits the GPU, the update stops with the reason and does not replace the installed backend with a CPU build. KoboldCpp uses whichever of its full and `nocuda` builds the feed contains, because both run on every GPU.

Archives are unpacked with limits of 20,000 entries, 16 GiB unpacked size, and 240 characters per path. Entries with unsafe or colliding names are rejected. A symbolic link is accepted only when it points to a file in the same folder of the same archive, as Linux builds do for their libraries, and it is written as a copy of that file.


Do not treat a newer upstream release as a tested compatibility statement. Check required features against the selected backend binary and keep deployment-specific sources in `config.yaml`.

## Endpoint differences

Both families support OpenAI-compatible text routing when the selected backend provides the requested endpoint.

KoboldCpp also handles router-recognized Stable Diffusion and ComfyUI-style paths through its single process.

Split mode sends `/v1/images/...`, `/sdapi/v1/...`, and `/sdcpp/v1/...` to `sd-server`. ComfyUI-style paths remain classified as image requests but fail if the configured backend does not implement them.

Split mode adapts `/v1/audio/transcriptions`, `/v1/audio/translations`, and `/api/extra/transcribe` to Whisper's `/inference` endpoint. Input is WAV-only. See [Whisper.cpp](Whisper.cpp).
