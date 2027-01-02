# API Reference

The router selects a `.kcpps` configuration and forwards recognized inference requests to its backend. An endpoint is usable only when the selected backend binary implements it and the selected configuration contains the required model components. Route recognition by the router does not add an API that is missing from KoboldCpp, llama.cpp, stable-diffusion.cpp, whisper.cpp, or vLLM.

Requests and responses retain streaming behavior. Server-sent event responses remain event streams.

The router does not decompress request bodies. A JSON request sent with `Content-Encoding: gzip` is refused with `400` `invalid_request_error`, because the router reads the JSON before forwarding. KoboldCpp v1.125.1 accepts gzip bodies, but not through the router.

## Model discovery

| Method and path | Result |
| --- | --- |
| `GET /v1/models` | User-facing text model IDs. |
| `GET /sdapi/v1/sd-models` | User-facing image model IDs. |
| `GET /router/v1/models` | Local and clustered records with capabilities, hashes, source, backend family, node, availability, and benchmark data when present. |

Cluster node IDs are not exposed through `/v1/models`. Image-only and combined configurations follow the availability rules in [Model Configs and Routing](Model-Configs-and-Routing).

A model disabled from the Models tab (or `POST /router/v1/site/models/state`) is omitted from listings and also rejected on inference: a request naming a disabled model returns the same HTTP 404 `model %q was not found` response as an unknown model ID, rather than loading and serving it.

## Text APIs

For KoboldCpp and split native backends, the router recognizes paths at `/v1` and `/v1/...` as text-side API paths unless a more specific image or voice classifier applies. vLLM routes use a strict method and path allowlist. Common backend APIs in this namespace include:

- `POST /v1/chat/completions`
- `POST /v1/completions`
- `POST /v1/responses`
- `POST /v1/responses/input_tokens`
- `POST /v1/messages`
- `POST /v1/messages/count_tokens`
- `POST /v1/rerank`
- `POST /v1/reranking`

The exact `/v1/...` operations depend on the selected text backend. The router also recognizes Kobold-compatible text paths:

- `/api/v1/generate`
- `/api/extra/generate/stream`
- `/api/extra/tokencount`

Ollama compatibility uses the official methods:

- `POST /api/show`
- `POST /api/generate`
- `POST /api/chat`
- `POST /api/embed`
- `GET /api/tags`
- `GET /api/ps`
- `GET /api/version`

KoboldCpp answers `/api/generate`, `/api/chat` and `/api/embed` itself; it reads `/api/chat` `options` from v1.126. For llama.cpp and vLLM, which have no Ollama API, the router translates them to `/v1/chat/completions` (or `/v1/completions` for `raw` generation) and `/v1/embeddings`, and turns the answer back into Ollama JSON or NDJSON. Ollama streams unless the request sets `"stream": false`. Translated fields: `messages` with `images` and `tool_calls`, `options` samplers (`num_predict` becomes `max_tokens`), `format` (`"json"` or a JSON schema), and `think`. Load-time options such as `num_ctx` and `keep_alive` are ignored; the `.kcpps` config decides them. A translated request must fit `limits.replay_buffer_mb`; a larger one is refused with `413`. KoboldCpp builds its own `/api/show` capabilities from v1.126; the router answers `/api/show` from its catalog instead.

Method mismatches return `405` with `Allow`. Ollama failures use `{"error":"message"}`. Generate and chat streams are NDJSON; each successful record exposes the router-visible model ID, while error-only records pass through unchanged. `/api/tags` is synthesized from deduplicated router-visible text models, and `/api/ps` contains only loaded models on healthy nodes. Backend-local model IDs are not exposed by either response.

The model-aware compatibility paths use the request model. Non-image KoboldCpp paths outside these groups are not proxied.

llama-server paths outside `/v1` (such as `/props`, `/slots`, `/tools`, `/tools/tasks*` and `/models/sse`) are not proxied on the public API. They are reachable only through the llama WebUI proxy at `/router/webuis/llama/`, which needs an administrator key.

## Decision APIs

Decision models answer structured questions about a state instead of generating text. The router serves them on:

- `POST /v1/systemone` under `backend_mode: llama_sdcpp`, for native llama.cpp decision GGUFs. It needs llama.cpp b11361 or newer.
- `POST /v1/systemone` and `POST /v1/decisions` under `backend_mode: vllm`, for vLLM decision models (see [vLLM](vLLM.md#decision-models)). Pooling readouts (`joint-schema`, `clef-flash`, `d3`) serve `/v1/systemone` only. `/v1/decisions` needs vLLM 0.33.0. Serve `/v1/systemone` with vLLM 0.34.0 or newer: from 0.34.0 vLLM refuses a request-supplied `chat_template_kwargs.chat_template` unless the model's `serve_args` include `--trust-request-chat-template`, while older runtimes accept it. The router does not filter request chat templates itself.

KoboldCpp has no decision API, so KoboldCpp configurations never serve decision routes.

The `/v1/systemone` request body carries `state` (a string, object, array, or chat messages), `questions` (`{id: {type: "choice" | "score" | "noul", instructions, criteria}}`), and optional `files`, `images`, or `audio` arrays of data URLs. The response is `{model, answers, usage}`, where `usage` reports `input_tokens` and zero `output_tokens`. The router rewrites `model` to the router-visible ID in both directions and passes `answers` through unchanged. Decision routes do not stream. vLLM also accepts `instructions`, `videos`, `chat_template_kwargs`, `joint` (DiffusionGemma only), `cache_salt`, `priority`, and `request_id` on `/v1/systemone`; each answer adds `probabilities`, `confidence`, and `legend`, and the response adds `id`, `object: "structured_decision"`, `created`, and `diagnostics`.

`/v1/decisions` (vLLM only) takes `model`, `input` (a string, or user messages with `input_text` parts; images are rejected), and `questions`, a list of `predicate`, `choice` (`choices`, 2 to 255) and `score` (`levels`, 2 to 10) entries, at most 64 per request. Optional fields are `safety_identifier`, `joint`, and `cache_salt`. The response is `{model, answers, usage}`: each answer has `type` and `name`, plus `probability` for a predicate or the chosen `choice` or `score` with `probabilities` and `confidence`.

Errors:

- The router answers `404` for a model without decision support, and for a backend without a decision route, without contacting the backend.
- llama-server answers `400` for a malformed request and `501` for image questions without `mmproj`.
- vLLM answers `400` for unknown fields or a malformed request.

A `/v1/systemone` request without `model` picks the decision model whose config sets `router_decision_default: true`. Without one, it picks a loaded decision model, else the first available decision model. Ties are broken by model ID in byte order, so uppercase IDs sort before lowercase ones. When several configs are marked, the first marked one wins and the router logs a warning. No decision model returns `503` `backend_unavailable`. `/v1/decisions` always needs `model`, as upstream. Selectorless vLLM operation routes such as `/tokenize` and `/generative_scoring` keep their own rule: the one loaded compatible model, else the one available model; several return `400` `ambiguous_model_selector`. Bodies larger than the replay buffer, such as large data-URL `files`, need the `X-Tensors-Model` header or the `model` query selector.

Once loaded, a decision config with `router_run_separate: true` stays loaded in its own process (see [Separate runtimes](Backends#separate-runtimes)), so it counts as a loaded decision model for this choice.

A decision-only model is refused with `404` on `/v1/chat/completions`, `/v1/completions`, `/v1/responses`, `/v1/messages`, `/v1/embeddings`, and Ollama `/api/generate` and `/api/chat`. It is left out of `/api/tags`, `/api/ps`, text benchmarks, and guardian candidates. `granite-switch` also generates text and keeps every text route.

`GET /v1/models` marks decision models with `architecture.output_modalities`: `["decisions"]`, or `["text","decisions"]` when the model also generates text. Other models have no `architecture` field.

Decision routes use the inference key class.

## vLLM serving APIs

The `vllm` backend allowlists stable online-serving operations for OpenAI Completions, Chat, Chat Batch, Responses, Embeddings, Transcriptions, Translations, Realtime transcription, Anthropic Messages and token counting, Cohere Embed and Rerank, Classification, Score, Pooling, Generative Scoring, SageMaker invocation, tokenize, detokenize, and the decision routes `/v1/systemone` and `/v1/decisions` (see Decision APIs). Request and response bodies, multipart fields, streaming, and extra upstream parameters pass through subject to router limits and model-name rewriting.

`POST /v1/messages/render`, `POST /v1/responses/render`, and `POST /cohere/v2/chat/render` return the tokenized prompt for a generation model without generating. They require a model selector and, on vLLM 0.30 or newer, `--enable-scale-out` in the model's `serve_args`.

`GET` and cancel operations below `/v1/responses/{id}` follow the node and runtime that created the response; vLLM has no `DELETE` route for stored responses. `/v1/realtime` holds its model lease for the complete WebSocket connection, including cluster forwarding.

Operational vLLM paths are separate and administrator-authenticated below `/router/v1/vllm/...`. Only health, version, load, metrics, tokenizer information, and configured dynamic LoRA or Elastic Expert Parallelism operations are reachable. Unknown operations and development, profiler, RPC, weight-transfer, sleep, checkpoint (`/checkpoint/*`), fault-tolerance (`/v1/fault_tolerance/*`), token-in/token-out (`/inference/v1/generate`), offline, gRPC, Ray, native multi-node, and disaggregated surfaces are not proxied.

Example:

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"hermes-8k","messages":[{"role":"user","content":"hello"}],"stream":true}'
```

## Embedding APIs

The router classifies these paths as embedding requests:

- `POST /v1/embeddings`
- `POST /v2/embed`
- `POST /api/embed`
- `POST /api/extra/embeddings`
- `POST /rerank`, `/v1/rerank`, and `/v2/rerank`
- `POST /classify`
- `POST /score` and `/v1/score`
- `POST /pooling`

The selected configuration must advertise an embedding component, and the selected backend must implement the requested compatibility form.

When no model selector is present in the JSON body, query, or `X-Tensors-Model` header, the router round-robins across healthy loaded configurations that explicitly advertise an embedding component. Cluster aliases for the same node runtime count once. If no eligible embedding configuration is loaded, the request passes through to the default embedding backend without loading a model.

## Image and video APIs

The router recognizes these route groups:

- `/v1/images/...`
- `/sdapi/v1/...`
- `/sdcpp/v1/...`
- `/prompt`, `/queue`, `/history`, `/view`, `/object_info`, `/system_stats`, and `/interrupt`
- `/history/...`, `/view/...`, `/object_info/...`, and `/upload/image...`

The router itself provides model selection behavior for `/sdapi/v1/options`, refresh handling at `/sdapi/v1/refresh-checkpoints`, and discovery at `/sdapi/v1/sd-models`. Discovery requests for LoRAs, upscalers, schedulers, samplers (`/sdapi/v1/samplers`), latent upscale modes (`/sdapi/v1/latent-upscale-modes`), the A1111 metadata stubs (`/sdapi/v1/embeddings`, `/hypernetworks`, `/sd-modules`, `/extensions`, `/script-info`, `/scripts`), progress, the last KoboldCpp generation (`GET /sdapi/v1/get_last.json`, which replaced `get_last.png` in KoboldCpp v1.121), and stable-diffusion.cpp capabilities use the active image runtime when the selected backend provides them.

`POST /sdapi/v1/interrupt` cancels generation on the loaded local image runtime and, on a cluster master, on every node holding an image model; it never loads a model and always answers `{}`. `/sdapi/v1/recovery-status` goes to the active image runtime without loading a model and answers `{"status":"unknown"}` when no image config is loaded.

KoboldCpp `/sdcpp/v1/img_gen` returns a router `kcpp-` job id. Polling it answers `404 job_not_found` once a newer KoboldCpp image job replaced it. Cancel on a `kcpp-` id and any raw `job_koboldcpp` request also answer `404 job_not_found`; stop a running KoboldCpp generation with `/sdapi/v1/interrupt` and its `genkey`.

The router answers `404 not_found` for these stable-diffusion.cpp paths, directly and through the sd-server WebUI proxy: model management (`/sdcpp/v1/models`, `/sdcpp/v1/models/*`, `/sdcpp/v1/model-files`, `/sdcpp/v1/recipes`), the DGL editor and jobs (`/sdcpp/v1/dgl/*`), media view (`/sdcpp/v1/view`) and the upscale endpoint stable-diffusion.cpp removed in master-1121 (`/sdcpp/v1/upscale`). KoboldCpp's `/sdcpp/v1/models/status`, `/models/load`, `/models/unload`, `/models/refresh`, `/sdcpp/v1/model-files` and `/sdcpp/v1/recipes` answer `404` in the same way: model selection belongs to the router.

ComfyUI-style paths are classified as image requests. They are not implemented by `sd-server` in the split llama.cpp and stable-diffusion.cpp backend. Stable-diffusion.cpp asynchronous submissions under `/sdcpp/v1/...` retain their selected route for later job polling.

### ComfyUI video generation

`POST /prompt` is inspected before being classified: a workflow that produces video (a known video sink node, or a frame-count input above one) is answered by the router itself rather than forwarded to KoboldCpp's image-only ComfyUI emulation. Everything else, including every still-image workflow, is unaffected and keeps going to the backend exactly as before.

A video workflow always targets whichever image-lane model is currently active, the same convention KoboldCpp's own emulation uses; it is not addressed by model ID and does not route across cluster nodes. The sampler node is found structurally (any node with both a `positive` and a `negative` input) rather than by class name, so it works across the different node names each video model family uses.

Once accepted, the router returns `{"prompt_id", "number", "node_errors"}` and generates in the background:

- `backend_mode: llama_sdcpp` submits an `/sdcpp/v1/vid_gen` job and polls it to completion.
- `backend_mode: kobold` issues a single `/sdapi/v1/txt2img` call with `frames` (capped at KoboldCpp's 480), `fps`, and `video_output_type: 1` (KoboldCpp's MJPG-AVI encoder, the only one of its two video containers that carries a MiniMax-H3 audio track).

LTX (LTXV / LTX-2.5), Wan2.2 sound-to-video (`WanSoundImageToVideo`), Wan, HunyuanVideo, MiniMax-H3, and SVD node names are recognized as video workflows.

`GET /history/{prompt_id}` and `GET /view?filename=...` answer only for a prompt ID or filename the router minted; anything else falls through to KoboldCpp's own `/history` and `/view`. A completed job's `/history` entry carries a `gifs` output whose `filename` ends in `.mp4`, matching the shape a generic ComfyUI video client expects, even though neither backend emits MP4 natively. `/view` supports range requests, so a player can seek without downloading the whole file. Every finished job is transcoded to H.264/AAC MP4 with ffmpeg before it is served; without a working ffmpeg, `POST /prompt` on a video workflow fails immediately with an explicit error rather than accepting a job it cannot finish. See [Deployment](Deployment) for the ffmpeg requirement and the scratch-space setting.

Because a job runs on the node that accepted it and its output stays on that node, `/history` and `/view` for a router-minted ID are answered only by that node and are never forwarded across the cluster.

### ComfyUI reference media uploads

`POST /upload/image` accepts reference images and reference audio (ComfyUI frontends upload audio through the same endpoint). Audio is recognized by an `audio/*` part type or by a `.wav`, `.mp3`, `.flac`, `.ogg`, `.opus`, `.m4a`, or `.aac` file name. Video is recognized by a `video/*` part type or by a `.mp4`, `.webm`, `.mkv`, `.mov`, or `.avi` file name. On `backend_mode: kobold` the upload is teed rather than diverted: it still reaches the backend unchanged, so image workflows that reference the returned name keep working, and the backend's response is returned verbatim. The router keeps its own copy under both the backend-assigned name and the uploaded file name. KoboldCpp names every upload `kcpp_img2img.jpg`, so a workflow with several references must name them by their uploaded file names. On `llama_sdcpp`, which has no ComfyUI upload endpoint, the router keeps the upload itself and answers with the uploaded file name.

Each upload is capped at 32 MiB, and all media one workflow references together is capped at 64 MiB. File names must be plain names: `..`, path separators, drive prefixes, and control characters are refused with `400`.

The router never forwards the workflow itself, so it resolves the media a video workflow loads from these copies:

- **Start and end frames**: a `LoadImage` node wired (directly or through resize-style nodes) into a `start_image`, `first_frame`, `init_image`, `end_image`, `last_frame`, or similar input, or into the `image` input of an image-to-video node such as `LTXVImgToVideo`. Without a wired start frame, the first reference image also serves as the start frame.
- **Reference images**: every other `LoadImage` node, in node order (multi-reference workflows such as MiniMax-H3 Ref2VA).
- **Reference audio**: `LoadAudio` and `VHS_LoadAudio`-style nodes, in node order.
- **Videos**: `LoadVideo` and `VHS_LoadVideo`-style nodes. A video upload wired into a `control_video` input goes to sd-server `control_video`; other video uploads go to `ref_videos`, in node order.
- **Video LoRAs**: `LoraLoader` and `LoraLoaderModelOnly` nodes, sent as `lora: [{"path", "multiplier"}]` with `strength_model` as the multiplier. Only the file name is sent; subfolders are stripped, and absolute paths or `..` are refused. The backend resolves the name against its own configured LoRA directory.

Per backend:

- `backend_mode: kobold`: reference images and then audio (as `data:audio/<type>;base64,...` items) go in `extra_images`, frames in `video_start_frame` / `video_end_frame`. KoboldCpp keeps at most four reference images, so a workflow with more is refused with code `too_many_reference_images`. A workflow with video uploads is refused with `400` and code `unsupported_media`.
- `backend_mode: llama_sdcpp`: frames go in `init_image` / `end_image`, reference images in `ref_images` and reference audio in `ref_audios` (as `data:audio/wav;base64,...` items) on `/sdcpp/v1/vid_gen`. This drives Wan2.2 sound-to-video and needs stable-diffusion.cpp `master-1014` or newer. sd-server reads reference audio only as WAV: the router sends WAV uploads unchanged and converts other formats with ffmpeg, keeping their sample rate and channels. The image config must load `sdaudioencoder` or `sdaudiovae`; without either, a workflow with reference audio is refused with `400` and code `unsupported_media`. A converted file larger than the per-prompt media cap is refused with `media_too_large`. Video uploads in `control_video` and `ref_videos` need stable-diffusion.cpp master-1176 and share the per-prompt media cap.

A workflow naming media the router never stored, or loading an audio upload as an image (or the reverse), is refused at submission.

## Voice APIs

The router recognizes:

- `POST /v1/audio/speech`
- `POST /v1/audio/transcriptions`
- `POST /v1/audio/translations`
- `GET /v1/audio/voices`
- `GET /audio/voices`
- `POST /api/extra/tts`
- `POST /api/extra/transcribe`
- `GET /v1/realtime` (WebSocket)

`/v1/realtime` serves vLLM speech models and llama.cpp configs with `realtime: true` (llama.cpp `b11946` or newer; full duplex needs `b12619`). It requires a model selector in the `model` query parameter or the `X-Tensors-Model` header, and audio is PCM16 mono. On llama.cpp the session runs in the model's text runtime and is one of three kinds: realtime transcription for models with a streaming audio encoder (Voxtral Realtime, or live ASR models opened with `?intent=transcription`), realtime conversation (LFM3-Audio and LFM3-Omni, with tool calls), or full duplex (Hibiki). A model without a streaming encoder answers with the error event "The current model does not support realtime transcription."

Availability depends on the selected backend and `.kcpps` voice fields. Configurations containing `whispermodel` or `transcribemodel` use the independent Whisper runtime for all three STT routes. KoboldCpp word timestamps (`return_timestamps`, `transcript`) need `transcribealigner` and a Qwen3-ASR transcription model. Under `backend_mode: llama_sdcpp`, text-to-speech needs llama.cpp b12238 or newer: `ttsmodel` loads the speech model and `ttswavtokenizer` its codec mmproj in the llama-server text runtime, and `POST /v1/audio/speech` reaches it. llama.cpp removed `--model-vocoder` and `--model-talker`, so `talkermodel` and `code2wavmodel` remain valid only under `kobold` and `vllm`.

OpenAI transcription and translation accept multipart audio input and `json`, `verbose_json`, `text`, `srt`, or `vtt` output. Translation is forced to English by route. Kobold transcription accepts JSON `audio_data`, `prompt`, `langcode` or `language`, and `suppress_non_speech`, returning `{"text":"..."}`. Split-mode transcription requires native WAV input; on the buffered request path, non-WAV input is converted with ffmpeg when it is available, and rejected with an explicit error when it is not. The streaming (large-body) path always requires native WAV, because ffmpeg conversion there is not implemented. See [Deployment](Deployment) for the ffmpeg requirement.

The model selector can be supplied in the multipart field, query, or `X-Tensors-Model` header. STT requests without a selector use automatic loaded/idle/queue-aware cluster scheduling described in [Cluster Routing](Cluster-Routing).

## Music APIs

The router classifies `/musicui`, `/musicui/...`, and `/api/extra/music/...` as music requests. They require backend support and the music components referenced by the selected `.kcpps` configuration.

## Explicit model control

Load a model:

```sh
curl http://127.0.0.1:8080/router/v1/load \
  -H "Content-Type: application/json" \
  -d '{"model":"hermes-8k"}'
```

Unload all active runtimes:

```sh
curl -X POST http://127.0.0.1:8080/router/v1/unload
```

Unload one target:

```sh
curl -X POST http://127.0.0.1:8080/router/v1/unload \
  -H "Content-Type: application/json" \
  -d '{"target":"image"}'
```

The target accepts `text`, `image`, `embeddings`, `voice`, `music`, or `all`.

`POST /router/v1/shutdown` is available in trusted-LAN mode or when secure mode has an admin key configured.

## Management APIs

Standalone and master routers expose administration routes in these groups:

- `/router/v1/load`, `/router/v1/unload`, and `/router/v1/shutdown`
- `/router/v1/models`
- `/router/v1/benchmarks` and `/router/v1/benchmarks/run`
- `/router/v1/site/inventory`
- `/router/v1/site/nodes/backends/profiles`, `/router/v1/site/nodes/backends/init` and `/router/v1/site/nodes/backends/init/cancel`. See [vLLM installation](#vllm-installation)
- `/router/v1/site/vllm-conversions/...`. See [vLLM config conversion](#vllm-config-conversion)
- `/router/v1/site/nodes/backends/launch-options`
- `/router/v1/site/backend-runtimes/...`: backend binaries, their sources and settings. See [Backend runtimes](#backend-runtimes)
- `/router/v1/site/download/...`
- `/router/v1/site/webuis/...`
- `/router/v1/site/routing-groups` (image models) and `/router/v1/site/text-routing-groups` (LLM models): one-way lending links. `GET ?node_id=&model_id=` lists links and candidates for an anchor, `POST {"anchor":{...},"lends_to":[...],"borrows_from":[...]}` replaces every link of the anchor, `DELETE ?node_id=&model_id=` removes them. See [Cluster-Routing](Cluster-Routing.md#backlog-lending)
- `/router/v1/site/guardian-models`: multimodal models that answer image requests for text-only models. `GET` lists assignments and candidates, `POST {"scope":"cluster|node|model","node_id":"","model_id":"","guardian":{"node_id":"","model_id":""}}` sets one, `DELETE ?scope=&node_id=&model_id=` clears one. See [Cluster-Routing](Cluster-Routing.md#guardian-models)
- `GET /router/v1/site/nodes/memory-fit?node_id={node_id}`: memory fit verdicts for every config on that node. See [Memory fit](Model-Configs-and-Routing.md#memory-fit)
- `/router/v1/site/analytics` and `POST /router/v1/site/analytics/flush`
- `GET /router/v1/site/store/download?node_id={node_id}`: a consistent copy of that node's router database
- `/router/v1/site/load-captures`
- `GET /router/v1/site/load-errors` and `DELETE /router/v1/site/load-errors`
- `/router/v1/site/cook/...` and `/router/v1/site/config-file/...`
- `/router/v1/site/model-files/...` and `/router/v1/site/model-assets/...`
- `/router/v1/site/security/...`: tokens and certificates of the router that answers (every role, not only masters). `GET status` (`identity_active`, `api_certificate_active`, `listeners` as a list of `{"name","bind","tls","restart_required"}` where `name` is `api`, `cluster` or `shared`, `profile`, `profile_restart_required`, and `secure_profile_blocker` when the router could not start with the secure profile); `POST profile` (rewrites `security.profile` in the router's `config.yaml` to `secure`; refused with 409 while the router could not start secure, while the profile comes from `--security-profile`, `webui.yaml` or the environment, or when admin tokens exist and the request carries none; takes effect after a restart); `GET|POST tokens` (`{"name","role","value"}`; the secret is returned once); `DELETE tokens/{id}`; `GET tokens/{id}/secret` (cluster tokens only); as soon as the router has an admin token, `POST tokens`, `DELETE tokens/{id}` and `GET tokens/{id}/secret` need one in every security profile and otherwise answer `403` `admin_token_required`; on a slave this also applies to the first admin token; `GET|POST certificates` (import `{"name","kind","certificate_pem","private_key_pem","activate"}`; `kind` is `api_certificate`, `identity`, `authority`, `trusted_authority` or `pinned_peer`); `POST certificates/generate` (`{"name","hosts","activate"}`); `POST certificates/{id}/activate` (identities and API certificates); `GET certificates/{id}/pem`; `DELETE certificates/{id}[?force=true]`; `POST authorities` (`{"name"}`); `POST authorities/{id}/issue` (`{"name","hosts","install_locally","activate"}`); `POST issue` (`{"authority_id","kind","name","hosts","activate"}`, `kind` is `identity` or `api_certificate`, `authority_id` names a local CA; the router creates the key and a certificate request, signs it with that CA, and installs the result with source `issued`; empty `hosts` uses the router's default identity hosts; returns `201` with the certificate; the body is the same as the master relay `POST issue` in [Security of slave nodes](#security-of-slave-nodes)); `GET summary` (see [Security summary](#security-summary)); `POST csr` (`{"name","kind","hosts"}`, `kind` is `identity` or `api_certificate`; empty `hosts` uses the router's default identity hosts; returns `201` with the pending key); `DELETE csr/{id}`; `POST install` (`{"certificate_pem","activate"}`; installs a certificate signed for one of this router's pending keys and returns `201` with the certificate, source `supplied`). Every certificate carries `source` (`created`, `supplied`, `migrated`, `issued` or `master`). Private keys of stored certificates are never returned. See [Tokens and Certificates](Tokens-and-Certificates)
- `/router/v1/site/security/nodes/{node_id}/...`: tokens and certificates of a slave, managed from the master. See [Security of slave nodes](#security-of-slave-nodes)

`GET /router/v1/site/nodes/backends/launch-options?node_id={node_id}&backend_id=vllm` reports the persisted vLLM launch options for a node. `POST` to the same path with `{"node_id":"...","backend_id":"vllm","options":{"hf_hub_offline":true,"transformers_offline":true,"hf_datasets_offline":true}}` stores the selection and unloads running runtimes so the next load applies it. Both forms are answered by the owning node, and a master forwards them to it over the matching `/router/v1/node/backends/launch-options` route.

### vLLM installation

| Request | Meaning |
| --- | --- |
| `GET /router/v1/site/nodes/backends/profiles?node_id={node_id}&backend_id=vllm` | What the node can install |
| `POST /router/v1/site/nodes/backends/init` with `{"node_id":"...","backend_id":"vllm","profile":"cuda"}` | Starts an install and answers `202` with the job. Without `profile`, `vllm.profile` of the node decides |
| `POST /router/v1/site/nodes/backends/init/cancel` with `{"node_id":"...","backend_id":"vllm"}` | Cancels the running install |

Both `POST` requests need an admin token in every security profile. Without one they answer `403` `admin_token_required`, or `401` from a `secure` router that has keys. The request cannot carry install settings. Each node uses its own, see [Allowing unverified installs](vLLM#allowing-unverified-installs).

The profiles answer has `node_id`, `backend_id`, `unverified_install_allowed` and a list `profiles`:

| Field | Meaning |
| --- | --- |
| `id`, `device` | Profile to send as `profile`, and the device it is for |
| `device_present` | Whether the device was found on the node |
| `device_unusable` | `true` if vLLM is installed for this device, which was found but cannot be used. Missing otherwise |
| `trust` | Trust tier: `tuf`, `operator-pinned`, `embedded-default` or `unverified` |
| `vllm_version` | Version that is installed |
| `download_bytes`, `installed_bytes`, `available_bytes` | Sizes and free space. A missing field means that it is not known |
| `recommended` | The profile that `vllm.profile` selects |
| `blocked_reason` | Why this profile cannot be installed now. Missing when it can |

Errors: `501` `node_update_required` (the router on the node is too old), `501` `companion_update_required` (its vLLM companion is too old), `503` `backend_not_initialized` (no companion on the node), and `502` `backend_initialization_error`, for example after a failed signature check.

`GET /router/v1/site/nodes/state?node_id={node_id}` shows the result in the backend `vllm`:

| Field | Meaning |
| --- | --- |
| `lifecycle_state` | `needs_init`, `initializing`, `ready`, `failed`, `unsupported` or `companion_missing` |
| `install_device` | `cpu`, `cuda` or `rocm`. Missing for signed installs and for installs made by an older version |
| `install_device_missing` | `true` if that device is not there now |
| `install_device_unusable` | `true` if the device is there, but PyTorch could not use it when it was last asked. See [Devices](vLLM#devices) |
| `install_proof` | `serving`: it served a test model. `import`: only the import was checked |
| `gguf_plugin_version` | Version of the installed GGUF plugin. Missing if this installation cannot load GGUF files. See [GGUF files](vLLM#gguf-files) |
| `gguf_plugin_error` | Why the GGUF plugin could not be added. vLLM itself works |
| `last_install_error` | The last install failed, and the installation in use still works |
| `manifest_trust`, `runtime_version` | Trust tier and vLLM version of the installation in use |

### vLLM config conversion

Creates a vLLM config from a KoboldCpp or llama.cpp config. See [Converting a config](vLLM#converting-a-config). All routes are below `/router/v1/site/vllm-conversions`. They need the same access as saving a config. A master forwards them to the node in `node_id`.

| Request | Does |
| --- | --- |
| `POST /preview` with `node_id`, `config` | Returns the suggested `name`, the `report` with one line for each setting, `incompatible`, `blockers`, `warnings`, the format `guide` and `config_sha256`. Writes no config |
| The same with `draft_id` | Also checks the uploaded or fetched files against the GGUF file |
| The same with `repository`, and optionally `revision` and `token` | Also returns `download`: exact `commit`, format, size and free space. Downloads no weights |
| `POST /drafts` with `node_id` | Opens a set of config and tokenizer files and returns its `id`. With `repository` the router fetches the files, otherwise they are uploaded |
| `PUT /drafts/file?node_id=&draft_id=&name=` | Uploads one file, at most 64 MiB, and 128 MiB for the set |
| `POST /apply` with `node_id`, `config`, `config_sha256`, `name`, `confirmed_losses`, and `draft_id` | Creates the config and answers `written: true` |
| `POST /apply` with `repository` and the commit as `revision` instead of `draft_id` | Starts the download and answers with `waiting`. On the CPU, `memory_share` sets `gpu_memory_utilization` |
| `GET /waiting?node_id=` | Conversions that wait for a download, with `state` `starting`, `downloading`, `paused`, `failed` or `done` |
| `POST /waiting/cancel` with `node_id`, `waiting_id` | Cancels the download and the conversion |

`confirmed_losses` names the fields whose report line has `needs_confirmation`. `allow_incompatible: true` converts an incompatible model anyway. `confirm_unsafe: true` allows a repository that Hugging Face has not marked as safe.

Errors: `409` `vllm_not_ready`, `config_changed` (the old config changed since the preview), `name_taken`, `downloader_unavailable` or `conversion_finishing`; `400` `conversion_blocked`, `incompatible_model`, `unsafe_repository`, `unconfirmed_losses` or `file_refused`; `403` `hugging_face_denied`; `404` `config_not_found`, `draft_not_found`, `repository_not_found` or `conversion_not_found`.

`GET /router/v1/site/inventory` reports for each node `vllm.ready`. It is missing for nodes with an older router.

### Load captures

Load-capture recording is opt-in on each node. The site endpoint merges enabled nodes and accepts repeated `node` parameters plus `status`, `kind`, `backend`, `from`, `to`, `limit`, and `cursor` filters. Summary records expose content hashes instead of local model paths.

Detailed records and paged output are available from:

- `GET /router/v1/site/load-captures/{attempt_id}?node_id={node_id}`
- `GET /router/v1/site/load-captures/{attempt_id}/output?node_id={node_id}&after_sequence={sequence}`

Details contain the sanitized KCPPS snapshot and asset hashes. Output payloads are base64-encoded JSON byte fields, preserve stdout/stderr ordering, and may be marked truncated when the configured capture limit is reached. Site routes require admin authentication; corresponding `/router/v1/node/load-captures/...` routes require the cluster token.

A request whose client disconnected before the backend answered is recorded with status `499` and `aborted: true`, not as a `502` backend failure.

`POST /router/v1/site/analytics/flush` writes the buffered analytics events out and folds the write-ahead log back into the database file. A master also asks every reachable slave over `/router/v1/node/analytics/flush`. The response lists the nodes that persisted their buffer and reports any node that could not.

`GET /router/v1/site/store/download?node_id={node_id}` streams the router database of one node as `application/vnd.sqlite3`, named `analytics-{node_id}-{UTC time}.sqlite`. The copy is taken after the buffered analytics events are written out, from a single point in time while the router keeps serving, and holds every table of the store: analytics, load captures, load errors, routing groups and lending decisions. Tokens and certificates live in a separate file and are never part of it. A master relays the download from a slave over `/router/v1/node/store/download`; the node is chosen by id from the cluster registry, never by address.

`DELETE /router/v1/site/load-errors` removes every recorded load error. A master also clears every reachable slave over `DELETE /router/v1/node/load-errors`. The response gives the number of rows removed, the nodes that were cleared, and any node that could not be.

Failed analytics events carry `error_message` (the router's reason, with the backend's answer when there was one, at most 512 bytes) and `upstream_status` (the last HTTP status the backend answered). Every event carries `queue_wait_ms`, the time between the request arriving and the start of backend work. No request or prompt content is stored.

Every node in `GET /router/v1/site/inventory` carries `api_certificate`: `{"present","name","source","not_after","fingerprint"}`, or `{"present":false}` when the node has no active API certificate. The field is omitted when the node's credential store is unavailable. A master includes the value each slave reports.

The WebUI catalog, session toggle, model load, and proxied browser routes are described in [Backend WebUI Interfaces](Backend-WebUI-Interfaces).

Slave nodes expose cluster-authenticated routes under `/router/v1/node/...` for registration, inference forwarding, model loading, inventory, configuration, assets, downloads, benchmarks, analytics, image backlog offloading, image interrupt, security, and backend WebUI access. `POST /router/v1/node/image/interrupt` is how a master passes `POST /sdapi/v1/interrupt` on to every node that holds an image model. These are internal coordination interfaces used by the master and `tensor-router-webui`, not stable inference APIs for normal clients.

### Security summary

`GET /router/v1/site/security/summary` returns the security state of the router that answers:

```json
{
  "node_id": "slave-a",
  "status": {"identity_active": true, "api_certificate_active": true, "listeners": [], "profile": "secure", "profile_restart_required": false},
  "api_certificate": {"present": true, "name": "api", "source": "master", "not_after": "2027-11-24T10:00:00Z", "fingerprint": "..."},
  "tokens": [],
  "certificates": [],
  "pending_keys": [],
  "default_hosts": ["slave-a.lan", "192.168.1.20"],
  "cluster": {"role": "slave", "server_bind": "0.0.0.0:8080", "bind": "0.0.0.0:8090", "public_url": "https://slave-a.lan:8090", "master_url": "https://master.lan:8090", "slave_urls": []},
  "cluster_peers": []
}
```

`status` is the `GET status` object. `api_certificate` is `{"present":false}` when no API certificate is active. `tokens` never contain secrets. Each pending key is `{"id","name","kind","dns_names","ip_addresses","request_pem","created_at"}`; its private key stays on the router. `default_hosts` are the host names and IP addresses suggested for new certificates. `cluster` holds `cluster.role`, `server.bind`, `cluster.bind`, `cluster.public_url`, `cluster.master_url` and `cluster.slave_urls` from the router configuration. It contains no secrets. The local, node and relayed summaries all carry it. `cluster_peers` lists, on a master, what it saw when each slave last registered: `{"node_id","dial_host","observed_ip","master_host"}`. `dial_host` is the host of the slave's `cluster.slave_urls` entry, `observed_ip` is the address the registration came from (behind NAT this is the NAT address), and `master_host` is the host the slave used to reach the master. The list is kept in memory, refills after a master restart as slaves register again, and is empty on slaves and standalone routers.

Credential errors use the usual error body: `400` for invalid input, including a signed certificate that matches no pending key, `404` for an unknown token, certificate or request, and `409` for a name already in use.

### Security of slave nodes

A slave serves its own security routes to the master under `/router/v1/node/security`. Masters and standalone routers answer `404` there. Like every node route, they require the cluster token, and a verified peer client certificate when the router serves HTTPS to its peers. When `cluster.bind` is set they are served only there.

| Method and path | Result |
| --- | --- |
| `GET summary` | [Security summary](#security-summary) of the slave. |
| `POST csr` | `{"name","kind","hosts"}`; `201` with the pending key. |
| `DELETE csr/{id}` | `204`. |
| `POST install` | `{"certificate_pem","activate"}`; `201` with the certificate, source `master`. |
| `POST trust` | `{"name","kind","certificate_pem"}`, `kind` is `trusted_authority` or `pinned_peer`; `201` with the certificate. A body with a private key is refused. |
| `POST certificates/generate` | `{"name","hosts","activate"}`; `201` with a self-signed identity whose key is made on the slave. |
| `POST certificates/{id}/activate` | Same answer as the local route. |
| `DELETE certificates/{id}[?force=true]` | `204`. |
| `GET certificates/{id}/pem` | The public certificate PEM. |
| `POST tokens` | `{"name","role","value"}`; `201` with `{"token","secret"}`. |
| `DELETE tokens/{id}` | `204`. |
| `POST cluster-token` | `{"name","value"}`; `{"token","created"}`, `201` when stored and `200` when the slave already held that secret. |
| `POST profile` | Rewrites `security.profile` in the slave's `config.yaml` to `secure`, like the local `POST profile`. Refused with `409` and the blocker message while the slave could not start secure (for example a non-loopback bind without inference and admin tokens) or while the profile comes from `--security-profile`, `webui.yaml` or the environment. Refused with `409` when the request carries no cluster token the slave accepts. Takes effect after a restart. Returns `200` with `{"profile","profile_restart_required","secure_profile_blocker"}` (`secure_profile_blocker` only when one applies). When the configuration already says `secure`, it returns the status. |

No node route accepts or returns a private key.

A master relays the same operations from `/router/v1/site/security/nodes/{node_id}/...`, so the WebUI never talks to a slave directly. These routes exist only on a master and answer `404` `not_found` on standalone routers and slaves. `GET summary`, `POST csr`, `DELETE csr/{id}`, `POST install`, `POST certificates/generate`, `POST certificates/{id}/activate`, `DELETE certificates/{id}[?force=true]`, `GET certificates/{id}/pem`, `POST tokens`, `DELETE tokens/{id}` and `POST profile` pass through unchanged. `POST tokens` and `DELETE tokens/{id}` need an admin token of the master in every security profile, as soon as the master has one. Three routes differ:

- `POST trust` also accepts `{"certificate_id"}` naming a CA or trusted CA stored on the master. The master sends that certificate's public PEM to the slave as a `trusted_authority`.
- `POST cluster-token` takes an optional `{"name"}`. The master sends its own cluster token to the slave and answers `400` when it has none.
- `POST issue` (`{"authority_id","kind","name","hosts","activate"}`, `kind` is `identity` or `api_certificate`) creates a certificate request on the slave, signs it with the master's CA, and installs the result on the slave with source `master`. When `hosts` is empty, the master fills it with the slave's `default_hosts`, the slave's `dial_host` and its `observed_ip`; slave-reported hosts that name the master are left out. Before signing, the master checks that the request names `name` and exactly those hosts; a mismatch answers `502`. It returns `201` with the certificate. When the check, signing or installing fails, the master deletes the request on the slave again. The private key never reaches the master. The local `POST /router/v1/site/security/issue` takes the same body.

An unknown `node_id` answers `404`, an unreachable slave `502`. Errors from the slave are passed on with the slave's status and message.

### Backend runtimes

These routes manage the KoboldCpp, llama.cpp, stable-diffusion.cpp and whisper.cpp binaries and settings of one node. [Backend Runtimes](Backend-Runtimes) explains the same functions in the WebUI. The prefix is `/router/v1/site/backend-runtimes`. On a master, `?node_id={node_id}` selects another node; without it the answering router is meant. `{backend}` is `koboldcpp`, `llama-server`, `sd-server` or `whisper-server`.

**Admin token:** every route marked "yes" needs an admin token in every security profile, also in `trusted_lan`. Without one the answer is `403` `admin_token_required`. With the `secure` profile a missing or unknown token is refused earlier with `401`, as on every management route.

| Method and path | Admin token always | Body and result |
| --- | --- | --- |
| `GET` (the prefix itself) | no | Everything about one node: `node_id`, `connection_encrypted`, `management`, `settings`, and per backend the used binary, running installations, history, source, update status and the latest `operation` |
| `GET /{backend}/events` | no | History of actions, newest first. `?limit=` from 1 to 200, default 50. Pass `next_before_id` as `?before_id=` for the next page |
| `GET /{backend}/releases` | yes | `releases` with their builds, and `rolling`: builds whose file is replaced in place and that no current release has. Asks the signed feed and GitHub |
| `POST /management` | yes | `{"action":"enable"}`, `disable` or `import_again`. `import_again` reads `config.yaml` anew |
| `POST /settings` | yes | `{"values":{"llama.extra_args":"[\"--threads\",\"4\"]"},"apply_now":true}`. Keys, kinds and current values are in `settings`; a list is JSON text |
| `POST /{backend}/source` | yes | `{"kind":"official","check_interval_hours":24}`, `{"kind":"github","repository_url","asset_pattern","include_prereleases"}` or `{"kind":"link","link_url","link_sha256"}`. `link_sha256` is optional |
| `POST /{backend}/check` | yes | Checks the official source for an update, or whether the file behind a link changed, and returns `update` |
| `POST /{backend}/install` | yes | See [Installing](#installing-a-backend); `202` |
| `PUT /{backend}/upload` | yes | See [Uploading](#uploading-a-backend); `202` |
| `POST /{backend}/activate` | yes | `{"installation_id"}`; `202` |
| `DELETE /{backend}/installations/{id}/files` | yes | Deletes the files and keeps the record; `202` |
| `POST /{backend}/operation/cancel` | yes | Cancels the running operation; `202` |

Unknown JSON fields are refused. A `202` answer contains the started `operation`. Read its progress from the overview: `state` is `running`, `succeeded`, `failed` or `cancelled`, and `step` names the current step. Only one operation runs per backend.

`apply_now` restarts the backends whose settings were sent, after their running requests finish, and answers `202` with `operations`. If KoboldCpp does not start with the new settings, the old values return. llama.cpp, stable-diffusion.cpp and whisper.cpp start only with the next model, so a wrong argument shows up there. If the wait is cancelled or takes longer than `limits.drain_timeout`, the values stay saved and apply at the next backend start. Settings marked `router_restart` always wait for a router restart; `pending_router_restart` lists them. Settings marked `next_install` are the [vLLM install settings](vLLM#allowing-unverified-installs); they apply to the next install and never restart a backend.

`wrapper_path` of a backend is the program that is started instead of it, if one is set. An operation can have a `note`, for example when an installed file was used again.

For a link, `update.state` is `not_installed`, `installed_not_in_use`, `up_to_date`, `available` (the file changed) or `unknown_version` (the server does not say).

The overview never contains tokens. In `extra_args`, the value of a secret flag such as `--hf-token` is shown as `(hidden)`.

#### Installing a backend

Send back what the update status or the release list showed:

```json
{"release_id": "...", "file_name": "...", "sha256": ["..."], "accept_unsigned": true, "activate": true}
```

`sha256` holds the SHA-256 of every file that was shown for the build, in the same order. A build that the signed feed does not name needs `sha256` and `accept_unsigned`; otherwise the answer is `409` `unsigned_build_not_confirmed`. `activate` also switches to the backend after the install.

A build with `problem` cannot be installed. A build with `missing_runtime` can: `summary` and `steps` say which libraries the release lacks and what to do about it.

For a link source with a SHA-256, send only `{"sha256":["<link_sha256>"],"activate":true}`. Without one, confirm the link itself: `{"link_url":"<link_url>","accept_unchecked":true,"activate":true}`; otherwise the answer is `409` `unchecked_file_not_confirmed`. A file that is already installed is not installed again.

#### Uploading a backend

The request body is the plain file, not multipart:

```bash
curl -X PUT -H "Authorization: Bearer $ADMIN_TOKEN" -H "Expect: 100-continue" -T llama-server.zip \
  "http://127.0.0.1:8080/router/v1/site/backend-runtimes/llama-server/upload?filename=llama-server.zip&label=my-build"
```

- `filename` decides the type: `.zip`, `.tar.gz`, `.tgz`, or a single program. A program that needs its own libraries must be uploaded as an archive.
- `label` is shown as the version. `sha256` is optional; if it does not match, the file is refused.
- `Content-Length` is required. The limit is 8 GiB, or `limits.max_stream_request_gb` when that is smaller. No other management route accepts more than `limits.max_control_body_mb`.
- An upload stops when no data arrives for 60 seconds. A master passes the bytes on and stores nothing.
- The answer comes when the file has arrived and contains its `sha256`. Unpacking and checking continue as the operation.

#### Errors

| Status | `type` | Meaning |
| --- | --- | --- |
| `403` | `admin_token_required` | No admin token |
| `404` | `node_not_found`, `backend_installation_not_found` | Unknown node or installation |
| `408` | `upload_stalled` | No data for 60 seconds |
| `409` | `backend_management_locked` | `backend.force_disable_backend_management` is set on that node |
| `409` | `backend_management_disabled` | Backend management is off |
| `409` | `backend_operation_active` | Another operation runs for this backend |
| `409` | `unsigned_build_not_confirmed`, `unchecked_file_not_confirmed` | The install needs a confirmation |
| `409` | `backend_source_changed`, `backend_release_gone` | What was shown is no longer current; load it again |
| `409` | `backend_installation_in_use`, `backend_installation_not_managed`, `backend_files_deleted` | The files cannot be deleted, or are gone |
| `409` | `config_file_invalid` | `import_again` cannot read `config.yaml` |
| `411`, `413` | `upload_size_required`, `upload_too_large` | Size missing or over the limit |
| `422` | `backend_file_mismatch` | The uploaded file does not have the expected SHA-256 or size |
| `429` | `backend_check_too_soon`, `github_rate_limit` | Wait before asking again |
| `501` | `node_update_required` | The node runs an older router |
| `502` | `backend_source_unavailable` | The signed feed or GitHub did not answer, or the feed cannot be trusted |
| `502` | `node_unreachable`, `node_refused_cluster_token` | The master cannot use the node |
| `503` | `router_draining` | The router is shutting down |
| `507` | `not_enough_space` | Too little free disk space |

A slave serves the same routes to its master under `/router/v1/node/backend-runtimes`, with the cluster token. It checks its own force switch. Standalone routers and masters answer `404` there, and a slave answers `404` on the site routes. `connection_encrypted` is `false` when the master reaches the node over plain HTTP; the cluster token can then be read on the network.

The WebUI serves these routes under `/api/backend-runtimes`. See [Security and Reverse Proxy](Security-and-Reverse-Proxy.md#backend-runtimes).

## Metrics

`GET /router/v1/metrics` returns Prometheus text exposition format 0.0.4 for this node. It exists only when `metrics.enabled: true`; otherwise the path answers `404`. Scrape every node separately, since a master does not aggregate its slaves.

Counters and histograms:

- `tensors_router_requests_total{route,model,status}`: finished requests. `route` is the route class used by analytics. `model` is a local catalog ID, `none` when no model was selected, or `other` for any ID outside the catalog, so clients cannot create label values.
- `tensors_router_request_duration_seconds{route}`: from request start until the response body closed, so a stream counts its full length.
- `tensors_router_model_load_duration_seconds{backend_mode,result}`: backend config loads, `result` is `ok` or `error`.
- `tensors_router_model_load_errors_total{phase,severity}`: the same events the Errors tab records.
- `tensors_router_transport_rejections_total`: requests refused because the transport memory budget was full.
- `tensors_router_idle_unloads_total{backend_mode}`: unloads caused by `router_idle_unload_seconds`.

Gauges, read at scrape time:

- `tensors_router_runtime_users`, `tensors_router_runtime_queue_waiters`, `tensors_router_runtime_loaded{model}` and `tensors_router_runtime_memory_estimate_bytes`, each labelled with `runtime` and `backend_mode`
- `tensors_router_offload_queue_pending{lane,model}` and `tensors_router_offload_queue_backlog{lane,model}`
- `tensors_router_transport_budget_used_bytes` and `tensors_router_transport_budget_limit_bytes`
- `tensors_router_cluster_peer_healthy{node}`: on a master, one series per slave
- `tensors_router_node_memory_used_bytes{kind}` and `tensors_router_node_memory_total_bytes{kind}`

Every series is capped at 1000 label combinations per metric; further combinations are counted under `other`.

## Authentication

- Inference keys authorize model APIs.
- Admin keys authorize site APIs, benchmarks, explicit load and unload, and shutdown.
- Metrics keys authorize only `GET /router/v1/metrics`. Admin keys are accepted there as well.
- The cluster token authorizes only `/router/v1/node/...` routes. When the router serves HTTPS, those routes also require a verified peer client certificate.

Send credentials as bearer tokens. Manage them as described in [Tokens and Certificates](Tokens-and-Certificates). See [Security and Reverse Proxy](Security-and-Reverse-Proxy) for profiles and network restrictions.
