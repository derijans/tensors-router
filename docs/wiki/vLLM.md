# vLLM

The `vllm` backend uses the resident `tensor-router-vllm` companion. The router executable does not link Python, vLLM, hardware plugins, or their package managers. The companion owns isolated runtime environments and vLLM child processes.

## Supported hosts

Release archives include the companion on Linux amd64, Linux arm64, and macOS arm64. Native Windows and Linux armv7 archives remain unchanged. Run a Linux archive inside WSL 2 for a Windows-hosted vLLM deployment; this is a Linux deployment and not native Windows support.

Signed profiles may describe NVIDIA CUDA, AMD ROCm, Intel XPU, CPU, and Apple Metal installation methods for x86, AArch64, and Apple Silicon where upstream supports that combination. A profile is published only after its exact wheel, source-build, or OCI method passes import and serving smoke tests on the matching platform or an approved vendor runner.

`profile: auto` chooses the highest-priority compatible accelerated profile, then CPU when no accelerator is detected. If an accelerator is detected but required drivers, SDKs, container engine, compiler, or OS packages are missing, initialization fails with prerequisite guidance. The companion never installs those prerequisites.

## Initialization

No runtime is installed during router startup or model loading. An administrator starts initialization from the selected Nodes panel or calls:

```http
POST /router/v1/site/nodes/backends/init
Content-Type: application/json

{"node_id":"local","backend_id":"vllm","profile":"auto"}
```

Initialization returns `202 Accepted`. Repeated requests return the active persistent job instead of creating another. Cancellation leaves the previous promoted environment intact. A staged environment is promoted only after artifact verification, import validation, and a serving smoke test.

The companion resolves its manifest from one of four trust tiers. Each runtime artifact has an exact version, URL, byte size, SHA-256 digest, installation method, compatibility fields, and prerequisites. Release builds embed the platform-matched `uv` 0.12.0 bootstrap; the release workflow verifies the embedded bytes before packaging. Runtime initialization extracts those bytes into the staged environment and uses content-addressed per-profile directories without modifying system Python, `pip`, `PATH`, or user environments. Stable versions are pinned; nightlies and runtime-resolved `latest` packages are rejected everywhere except the `unverified` tier, which pins nothing at all.

### Manifest trust tiers

| Tier | When it applies | Guarantee |
|---|---|---|
| `tuf` | `vllm.tuf_repository_url` is set and `runtimes/vllm/<os>-<arch>.json` is published | Independently signed, expiring, revocable, rollback-protected |
| `operator-pinned` | `vllm.tuf_repository_url` is empty and `vllm.manifest_sha256` plus `vllm.manifest_size` pin a local `vllm.manifest_path` | Bytes fixed by an operator-supplied digest and length |
| `embedded-default` | TUF metadata verified but no runtime manifest has been published for this platform | Bytes fixed by the manifest compiled into the release binary |
| `unverified` | `vllm.allow_unverified_install` is `true` and neither of the above resolved a manifest | None. `uv pip install vllm` runs against PyPI with no artifact list to check bytes against |

The companion falls back to `embedded-default`, and from there to `unverified` if enabled, only after the TUF metadata chain refreshes successfully and the platform's target turns out not to exist. A signature, expiry, rollback, transport, or digest failure is never a reason to fall back: those still fail closed with the previous environment untouched. An operator-pinned manifest never falls back either, because a missing or mismatched pinned file is an error rather than an invitation to install something else. Nothing parsed from a TUF-signed or operator-pinned manifest can ever select the `unverified` tier; it is only reachable through the explicit config flag.

As of this writing, no `runtimes/vllm/*` TUF target has been published (it requires an evidence bundle from protected self-hosted GPU runners this deployment does not have) and `internal/vllm/defaults/` ships no embedded manifests, so `tuf` and `embedded-default` both currently fail for every platform. Until one of those is populated, `unverified` is the only tier that can actually install vLLM. Set it deliberately:

```yaml
vllm:
  allow_unverified_install: true
  # unverified_vllm_version pins the exact release; empty installs latest, which is
  # unpinned even by version. unverified_python_version defaults to 3.12 when empty.
  # unverified_extra_index_url reaches a CUDA/ROCm-specific torch wheel index.
  unverified_vllm_version: "0.34.0"
  unverified_python_version: "3.12"
  unverified_extra_index_url: "https://download.pytorch.org/whl/cu130"
```

The active tier is reported as `manifest_trust` on the vLLM state and logged as a warning whenever it is not `tuf`. Publishing a reviewed bundle under `tuf/profile-evidence/` is what moves a platform to the `tuf` tier.

### Initializing an unverified install per platform

Initialization is the same everywhere: set the options above, open the node in the WebUI, and press **backend needs init**. What differs is whether PyPI can supply a usable build.

| Host | Works | Notes |
| --- | --- | --- |
| CUDA | Yes | PyPI vLLM wheels are CUDA 13.0 builds from 0.33.0; the NVIDIA driver must support CUDA 13.0. Point `unverified_extra_index_url` at the matching torch index, for example `https://download.pytorch.org/whl/cu130`. |
| CPU | Yes for import; serving depends on the release | The published wheels are built for CUDA, so a CPU-only host can install and import but may not serve. |
| ROCm | **No** | Upstream publishes ROCm 10.0 wheels on `https://wheels.vllm.ai/rocm/<version>/rocm100` (ROCm 7.2 was dropped in 0.34.0), never on PyPI. The router has not tested that index; the OCI route with a ROCm vendor image stays the supported path. |

On ROCm the resolver has no good answer. Left on uv's default index strategy it cannot satisfy the dependency graph at all; widened, it silently prefers PyPI's newer **CUDA** torch and produces a complete, importable, entirely unusable stack. The smoke test therefore inspects the resolved torch build and fails with an explanation rather than letting a mismatched install look successful:

```
this host reports a ROCm accelerator but the resolved torch "2.13.0+cu130" is a CUDA
build; PyPI publishes only CUDA vLLM wheels, so an unverified install cannot target
ROCm - use an OCI profile built for ROCm instead
```

A ROCm deployment needs a vendor image such as `rocm/vllm`, which is the `oci` installation method rather than the unverified PyPI path. Note that an OCI runtime is launched through the local container engine, so the router has to run somewhere a container engine is reachable - the published router images deliberately contain none.

Vendor images that install their interpreter under `/root` cannot run as the host user. For those, set:

```yaml
vllm:
  oci_run_as_image_user: true
```

This drops only the forced host-user mapping. The read-only root filesystem, dropped capabilities, and `no-new-privileges` all still apply. It is off by default because anything the runtime writes then lands as the image's user rather than yours.

OCI profiles additionally pin the imported image by immutable `sha256:` image ID, require a preinstalled Docker or Podman engine, and run with read-only model mounts, a private socket mount, dropped capabilities, offline model-loading variables, and only the device mappings declared by the signed profile. The companion never installs the engine.

Model loading is offline and never installs or downloads packages or models. A vLLM inference request before successful initialization returns `503` with `backend_not_initialized`.

## Launch options

Three offline switches applied to every runtime process are selectable per node rather than fixed:

| Option | Environment variable |
| --- | --- |
| `hf_hub_offline` | `HF_HUB_OFFLINE` |
| `transformers_offline` | `TRANSFORMERS_OFFLINE` |
| `hf_datasets_offline` | `HF_DATASETS_OFFLINE` |

All three default to on, which keeps a running model from reaching Hugging Face so only the local pinned snapshot is used. Turning one off lets vLLM resolve missing files over the network, which is occasionally needed for a model whose snapshot is incomplete.

Select them in the vLLM section of the Nodes panel and press **Apply and reload**. The choice is stored in the companion's data directory and survives a router or companion restart. Applying unloads any running runtime, because the environment is fixed when the process starts; the next load uses the new selection. The same values are readable and writable through `/router/v1/site/nodes/backends/launch-options`.

## Model configuration

Set `backend_mode` and a `vllm` section in the `.kcpps` file:

```json
{
  "backend_mode": "vllm",
  "vllm": {
    "snapshot": {
      "repository": "organization/model",
      "revision": "full-immutable-revision",
      "path": "/models/snapshots/organization/model/full-immutable-revision",
      "tree_digest": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    },
    "runner": "generate",
    "task": "generate",
    "served_names": ["example-model"],
    "static_adapters": [],
    "settings": {
      "dtype": "auto",
      "max_model_length": 8192,
      "gpu_memory_utilization": 0.9,
      "tensor_parallel_size": 1,
      "pipeline_parallel_size": 1,
      "data_parallel_size": 1,
      "max_number_sequences": 64,
      "max_num_active_seqs": 32,
      "enable_chunked_prefill": true,
      "enable_extensible_kv_cache": false
    },
    "serve_args": [],
    "trust_remote_code": false,
    "trust_request_mm_kwargs": false,
    "external_tool_servers": []
  }
}
```

`runner` selects the lazy generation, pooling, or speech runtime. It accepts `generate`, `pooling` and `transcription`, or is left empty. `transcription` keeps the model on the voice lane and launches the upstream generate runner (`--runner generate`), because vLLM has no transcription runner.

Each node has one pooling runtime. Only a `runner: pooling` config with `router_run_separate: true` (or the legacy `run_embed_separate: true`) loads into it; other pooling configs share the generation runtime. Loading another such config replaces the one in the pooling runtime. Another config's `router_unload_policy` never unloads the pooling runtime, and memory-fit planning does not count it as freed. Its own idle unload, an explicit unload of the `embeddings` target, and shutdown still unload it. See [Separate runtimes](Backends#separate-runtimes).

`task` refines the lane. Generation tasks are `generate`, `generation`, `text`, `chat`, `multimodal` and `generative_scoring`. Pooling tasks are `embed`, `embedding`, `embeddings`, `classify`, `classification`, `score`, `scoring`, `reward`, `rerank`, `pooling`, `token_embed` and `token_classify`. Speech tasks are `speech`, `transcription`, `translation` and `realtime`. Use `token_embed` and `token_classify` with `runner: pooling`. A `token_embed` model serves token embeddings on `/v1/embeddings` only, not on `/v2/embed`, and needs vLLM 0.33.0. Every pooling task is served on `/pooling`.

The settings map to `vllm serve` options. `enable_chunked_prefill` emits `--enable-chunked-prefill` or `--no-enable-chunked-prefill`. `enable_extensible_kv_cache` emits `--enable-extensible-kv-cache` or `--no-enable-extensible-kv-cache` and needs vLLM 0.34.0; older releases exit on the unknown flag. When a boolean setting is left out, the router emits nothing and vLLM keeps its default. From 0.34.0 an unset `gpu_memory_utilization` means 1.0 with the extensible KV cache, sized from the memory free after warmup. When an image or voice lane shares the GPU and loads after the vLLM runtime, set `gpu_memory_utilization` or `enable_extensible_kv_cache: false`.

The local snapshot path and normalized tree digest identify immutable Hugging Face snapshot contents. Served names and static adapters become catalog aliases without changing snapshot identity.

The companion launches each runtime with `vllm serve`, as `python -I -m vllm.entrypoints.cli.main serve <snapshot path>`, bound to its private Unix-domain socket and pinned to one API server process. The deprecated `vllm.entrypoints.openai.api_server` module is no longer used, so the runtime needs a vLLM release that ships the `vllm serve` CLI module (0.7.3 or newer; `--runner` raises the practical floor further).

Typed settings cover common controls. Ordered `serve_args` retain upstream features that are not router-owned, including architecture, quantization, loader, reasoning parser, multimodal processor, speculative decoding, and local parallelism choices. Listener addresses, API keys, API server count, development mode, gRPC, Ray, remote data-parallel addresses, vLLM-Omni delegation, arbitrary middleware, unrestricted plugins, and similar router-bypassing options are rejected. A router-owned option is rejected in every form vLLM's parser accepts: `--name=value`, underscores for dashes, dotted JSON keys such as `--hf-overrides.architectures`, and unambiguous abbreviations such as `--trust-remote`.

`--enable-scale-out` is accepted. vLLM 0.30 registers the render endpoints, `/derender`, and `/inference/v1/generate` only when it is set. The router proxies the render endpoints listed in the API boundary below; `/derender` and `/inference/v1/generate` stay unreachable because the router does not allowlist them.

`max_num_active_seqs` (vLLM 0.31 and newer) caps how many sequences run at once, separately from `max_number_sequences`, and must not exceed it.

Remote code, per-request multimodal processor arguments (`trust_request_mm_kwargs`, vLLM 0.31 and newer) and external tool servers default to disabled. Both the router configuration and model configuration must explicitly enable their respective use; `--trust-remote-code` and `--trust-request-mm-kwargs` are also rejected in `serve_args`, so the typed fields are the only way to set them. Tool servers use explicit `host:port` entries; URLs, credentials, paths, queries, and comma injection are rejected.

### Decision models

The router detects a vLLM decision model from its snapshot. It reads `architectures[0]` from the snapshot's `config.json`; a snapshot with `decision_config.json` counts as Decision 3.0. The architecture picks an upstream read strategy, and the model is a decision model only when the strategy's task family matches the configuration's `runner` and `task`. The model list reports it under `capabilities.decisions` as `{type, generates_text}`.

| Architecture | `decision_type` | Runner | Generates text |
| --- | --- | --- | --- |
| `Qwen3ForCausalLM`, `Qwen3_5ForConditionalGeneration`, `Qwen3_5MoeForConditionalGeneration`, `Gemma4ForCausalLM`, `Gemma4ForConditionalGeneration`, `Gemma4UnifiedForConditionalGeneration` | `next-token` | generation | yes |
| `Lfm2VlForConditionalGeneration` (Liquid d1) | `liquid` | generation | yes |
| `DiffusionGemmaForBlockDiffusion` | `diffusion-canvas` | generation | yes |
| `ClefOmniForJointSchema` | `joint-schema` | `pooling`, `task: token_classify` | no |
| `ClefFlashForJointSchema` | `clef-flash` | `pooling`, `task: token_classify` | no |
| Decision 3.0 (`decision_config.json`) | `d3` | `pooling` | no |

A pooling-runner decision model with `router_run_separate: true` runs in the pooling runtime and stays loaded there. A generation-runner decision model with `router_run_separate: true` (or `run_embed_separate: true`) is marked as failed in the model list: `router_run_separate is not supported for vLLM decision models on the generation runner; only pooling-runner decision models run separately`.

`next-token` needs log probabilities. When `serve_args` set `--logprobs-mode raw_logits` or `processed_logits`, the model is not a decision model. Gemma 4, Clef-Flash and Decision 3.0 readouts need vLLM 0.33.0.

`decision_type` at the top level of the `.kcpps` file overrides detection: `auto` (or empty) reads the snapshot, `none` turns decision support off, and one of the ids in the table forces that strategy without reading the snapshot. A forced strategy whose task family does not match the runner is ignored. Any other value marks the configuration as failed in the model list, and the cook rejects it with `unknown_decision_type`.

vLLM cannot serve JevK5 (`Qwen3_5ForCausalLM` has no read strategy), Valen-Decision 1.5 and the Gemma 4 Open-Jev variant (remote-code architectures vLLM does not register), or the GGUF-only Winnow E4B. Use their GGUF files with llama.cpp.

## API boundary

Stable vLLM online-serving inference is exposed through the router's inference authentication: OpenAI Completions, Chat, Chat Batch, Responses, Embeddings, Transcriptions, Translations, Realtime transcription, Anthropic Messages and token counting, Cohere Embed and Rerank, Classification, Score, Pooling, Generative Scoring, SageMaker invocation, tokenize, detokenize, and, for decision models, `/v1/systemone` and `/v1/decisions` ([Decision APIs](API-Reference.md#decision-apis)).

Prompt render previews are exposed the same way for generation models: `POST /v1/messages/render`, `POST /v1/responses/render`, and `POST /cohere/v2/chat/render`. They return the tokenized prompt without running generation and need `--enable-scale-out` in the model's `serve_args` on vLLM 0.30 or newer; without it vLLM answers `404`.

Health, version, load, metrics, tokenizer information, dynamic LoRA, and Elastic Expert Parallelism are available only under the administrator-authenticated `/router/v1/vllm/...` namespace. Dynamic LoRA and EEP also require their separate configuration switches.

Development, profiler, arbitrary RPC, weight-transfer, sleep, offline Python, native multi-node, disaggregated, gRPC, Ray, token-in/token-out generation (`/inference/v1/generate`), and derenderer surfaces are not proxied. vLLM-Omni is a separate project and is outside this backend.

The router connects to vLLM over a private Unix-domain socket. It strips client and backend credentials and hop-by-hop headers, applies router limits, and allowlists every method and path. See the upstream [security guidance](https://docs.vllm.ai/en/stable/usage/security/), [online-serving surface](https://docs.vllm.ai/en/latest/serving/online_serving/), [Realtime API](https://docs.vllm.ai/en/stable/serving/online_serving/speech_to_text/), and [installation matrix](https://docs.vllm.ai/en/stable/getting_started/installation/index.html).

## Release profile gates

Every signed hardware profile must pass its installation method on the matching platform or vendor runner. Required gates are import and serving smoke tests, the Go suite and race tests, WebUI checks, `govulncheck`, npm audit, Python dependency audit of the resolved environment, and container/runtime vulnerability scans. Failure prevents that profile from entering signed TUF targets. A companion binary can therefore be present while a requested profile remains unavailable.
