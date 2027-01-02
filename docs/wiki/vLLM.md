# vLLM

The `vllm` backend uses the resident `tensor-router-vllm` companion. The router executable does not link Python, vLLM, hardware plugins, or their package managers. The companion owns isolated runtime environments and vLLM child processes.

## Supported hosts

Release archives include the companion on Linux amd64, Linux arm64, and macOS arm64. Native Windows and Linux armv7 archives remain unchanged. Run a Linux archive inside WSL 2 for a Windows-hosted vLLM deployment; this is a Linux deployment and not native Windows support.

Signed profiles may describe NVIDIA CUDA, AMD ROCm, Intel XPU, CPU, and Apple Metal installation methods for x86, AArch64, and Apple Silicon where upstream supports that combination. A profile is published only after its exact wheel, source-build, or OCI method passes import and serving smoke tests on the matching platform or an approved vendor runner.

Without a signed profile, vLLM can be installed from public package indexes on Linux. See [Installing vLLM](#installing-vllm). There are no such packages for macOS.

`profile: auto` chooses the highest-priority compatible accelerated profile, then CPU when no accelerator is detected. If required drivers, SDKs, container engine, compiler, or OS packages are missing, the install fails and names them. The companion never installs those prerequisites.

## Installing vLLM

No runtime is installed during router startup or model loading. An administrator installs it from the WebUI:

1. Open the **Nodes** tab, show the backends of the node, and press **Install vLLM**.
2. Pick a device. The dialog shows for each one whether it was found, the download and installed size, the free space, how far the packages are trusted, and why a device is blocked.
3. Press **Install vLLM**. The panel shows the progress, and **Cancel** stops it.

If the dialog says that installing from public package indexes is turned off, see [Allowing unverified installs](#allowing-unverified-installs). Today this applies to every platform, because no signed manifest is published yet.

Starting and cancelling an install need an admin token in every security profile, also with `trusted_lan`. See [Who may change backends](Backend-Runtimes#who-may-change-backends).

Once vLLM is installed, the button reads **Change installation**. Use it to switch the device or to install again. The current installation stays in use until the new one is ready. It is deleted once the new one is active and no model uses it, so going back means installing again. If the new install fails or is cancelled, the current one stays, and the panel shows the error.

The same through the API:

```http
POST /router/v1/site/nodes/backends/init
Content-Type: application/json

{"node_id":"local","backend_id":"vllm","profile":"cuda"}
```

The answer is `202 Accepted`. Repeated requests return the active job instead of creating another. An install that was interrupted by a router restart continues afterwards with the settings that apply then. If unverified installs were turned off meanwhile, it stops. See [API Reference](API-Reference#vllm-installation).

### Devices

The `unverified` tier offers these profiles. All three install into a Python virtual environment managed by `uv`, in and outside containers, and each brings its own Python. No container engine is needed.

| Profile | Platform | Packages | Download | Installed | Needs |
| --- | --- | --- | --- | --- | --- |
| `cpu` | Linux amd64, arm64 | vLLM 0.36.0 CPU wheel from GitHub, CPU build of PyTorch | about 1.3 GB | 3.3 GB | glibc 2.39, `libnuma.so.1`, `g++`; on amd64 a processor with AVX2 or AVX-512 |
| `cuda` | Linux amd64, arm64 | vLLM from PyPI, built for CUDA 13, and its [GGUF plugin](#gguf-files) | about 4.2 GB | 9.3 GB | glibc 2.28; to run models, an NVIDIA driver R580 or newer |
| `rocm` | Linux amd64 | vLLM 0.36.0 from `wheels.vllm.ai`, with its own ROCm 10 libraries | about 16.5 GB | 23.4 GB | glibc 2.35; to run models, the amdgpu driver with `/dev/kfd` and `/dev/dri` |

The sizes were measured on amd64. The install needs 10 percent more free space than the installed size, and the router checks that before it downloads anything.

On the CPU, vLLM compiles code whenever it loads a model, so `g++` must stay installed. The first start of a model takes longest.

On NVIDIA and AMD GPUs, vLLM uses Triton, which needs a C compiler such as `gcc` when a model runs. The router does not check for it. The published vLLM images contain `gcc` and `g++` in all variants.

`auto` picks the device that was found, and CPU when there is none. A signed or pinned manifest brings its own profiles, and those need their device to be present.

**A device that is missing:** `cuda` and `rocm` can be installed on a machine without that GPU, for example to prepare an image. vLLM then cannot run models there.

**A device that is found but not usable:** the install is kept, because its packages are fine. Installing again does not help; the machine has to be fixed:

| Device | Check |
| --- | --- |
| NVIDIA | The driver is 580 or newer. The router may open `/dev/nvidia*`. In a container, the GPU is passed through together with its driver |
| AMD | The machine has an AMD GPU that the ROCm build supports: `gfx90a`, `gfx942`, `gfx950`, `gfx1100`, `gfx1101`, `gfx1150`, `gfx1151`, `gfx1200` or `gfx1201`. The router may open `/dev/kfd` and `/dev/dri`, usually through the groups `render` and `video`. `/dev/kfd` can also exist without any AMD GPU, as soon as the driver is loaded |

The panel follows the machine. It looks for the device each time it refreshes, so an added or removed GPU shows up at once. Whether vLLM can use the GPU only PyTorch can tell, and that takes several seconds. The router therefore asks it when vLLM is installed, when the router starts, when the device appears, and when you open the install dialog, at most once a minute. So after fixing a driver or permissions, restart the router or open the dialog. Permissions through a group always need a restart.

### What "not proven to serve" means

The panel states what was checked when vLLM was installed:

- **It served a test model when it was installed.** A signed or pinned profile loads a small model and answers a request before it is used.
- **Installed, not proven to serve.** The packages of the `unverified` tier have no test model. The router checked that vLLM has the expected version, that it can be imported, and that PyTorch is built for the chosen device. If one of these fails, the install fails. Whether a model runs shows only when you load one.

### Allowing unverified installs

Without a signed or pinned manifest, vLLM is installed only if an administrator allows packages that nothing checks. This is off by default. Whoever controls one of the package sources can then run code on the node.

The settings live in the router database of the node. They take their values from `config.yaml` until they are changed in the WebUI:

1. Turn on backend management for the node in the **Backends** tab. See [Backend Runtimes](Backend-Runtimes).
2. On the **Nodes** tab press **Install vLLM**, then **Allow or change settings**.
3. Tick `vllm.allow_unverified_install` and save. It applies to the next install, without a router restart.

While backend management is off or locked on the node, `config.yaml` decides:

```yaml
vllm:
  allow_unverified_install: true
```

Each node of a cluster uses its own settings, also when the install is started on the master.

| Setting | Applies to | Empty means |
| --- | --- | --- |
| `vllm.unverified_vllm_version` | `cuda`. With a version other than 0.36.0, `cpu` and `rocm` are blocked, because their file names cannot be derived | 0.36.0 |
| `vllm.unverified_python_version` | `cpu`, `cuda` | 3.12. `rocm` always uses 3.14 |
| `vllm.unverified_index_url` | All devices; replaces PyPI, for example with a local mirror | PyPI |
| `vllm.unverified_extra_index_url` | `cuda` | No additional index |

Leave the additional index empty unless you need one. PyPI already has the CUDA build, and with a PyTorch index such as `https://download.pytorch.org/whl/cu130` the install can fail, because that index also carries an older version of another package.

The database does not store index addresses that contain a user name or password, because it can be downloaded. Such an address can stay in `config.yaml`, where it keeps working until another one is saved.

### Manifest trust tiers

| Tier | When it applies | Guarantee |
|---|---|---|
| `tuf` | `vllm.tuf_repository_url` is set and `runtimes/vllm/<os>-<arch>.json` is published | Independently signed, expiring, revocable, rollback-protected |
| `operator-pinned` | `vllm.tuf_repository_url` is empty and `vllm.manifest_sha256` plus `vllm.manifest_size` pin a local `vllm.manifest_path` | Bytes fixed by an operator-supplied digest and length |
| `embedded-default` | TUF metadata verified but no runtime manifest has been published for this platform | Bytes fixed by the manifest compiled into the release binary |
| `unverified` | `vllm.allow_unverified_install` is `true` and none of the above has a manifest | None. The version is fixed, but nothing checks the packages or their dependencies |

In the first three tiers each artifact has an exact version, URL, byte size, SHA-256 digest, installation method, compatibility fields, and prerequisites. An environment is used only after artifact verification, import validation, and a serving smoke test. Stable versions are pinned; nightlies are rejected.

The companion falls back to `embedded-default`, and from there to `unverified` if allowed, only after the TUF metadata chain refreshes successfully and the platform's target turns out not to exist. A signature, expiry, rollback, transport, or digest failure is never a reason to fall back: the install then fails, and the dialog shows the error instead of a choice of devices. An operator-pinned manifest never falls back either. Nothing in a signed or pinned manifest can select the `unverified` tier.

As of this writing, no `runtimes/vllm/*` TUF target has been published (it requires an evidence bundle from protected self-hosted GPU runners) and `internal/vllm/defaults/` ships no embedded manifests. Until one of those is populated, `unverified` is the only tier that can install vLLM.

The tier in use is reported as `manifest_trust` on the vLLM state and logged whenever it is not `tuf`. The Nodes panel marks an unverified install in red. Publishing a reviewed bundle under `tuf/profile-evidence/` is what moves a platform to the `tuf` tier.

### Where the files are

Everything is below `vllm.data_dir`: the environments in `environments`, one folder per install, the interpreters in `python`, unfinished installs in `staging`, and temporary files of running models in `tmp`. System Python, `pip`, `PATH`, and user environments are not changed. Release builds embed `uv` 0.12.0; the release workflow verifies the embedded bytes before packaging.

An older router cannot read the state files of this version. To go back to an older release, delete `<data_dir>/state/active-environment.json` and install again.

vLLM writes compiled code to `<data_dir>/tmp` and runs it from there, about 160 MB for a small model on the CPU. So `vllm.data_dir` must not be mounted with `noexec`. The system's `/tmp` can be small and `noexec`, as in the supplied Compose files. The router empties `<data_dir>/tmp` at each start.

### OCI profiles

A signed or pinned manifest can also name a container image. The image is pinned by its immutable `sha256:` ID. This needs a preinstalled Docker or Podman engine where the router runs, which the published router images deliberately do not contain. For ROCm the upstream image is `vllm/vllm-openai-rocm`; `rocm/vllm` is deprecated. OCI is not needed for ROCm: the `rocm` profile above installs without a container engine.

OCI runtimes run with read-only model mounts, a private socket mount, dropped capabilities, offline model-loading variables, and only the device mappings declared by the signed profile. The companion never installs the engine.

Vendor images that install their interpreter under `/root` cannot run as the host user. For those, set:

```yaml
vllm:
  oci_run_as_image_user: true
```

This drops only the forced host-user mapping. The read-only root filesystem, dropped capabilities, and `no-new-privileges` all still apply. It is off by default because anything the runtime writes then lands as the image's user rather than yours.

Model loading is offline and never installs or downloads packages or models. A vLLM inference request before vLLM is installed returns `503` with `backend_not_initialized`.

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

Create and edit vLLM configs in the WebUI under **Cook** > **Quick cook**:

1. Press **New**, and under **Runtime** set the backend to **vLLM**. The **vLLM** section opens.
2. Fill in **Model folder** and **Model folder SHA-256**. Both are required.
3. Set what else you need, and press **Save**. Values you leave empty are left out, and vLLM uses its defaults.

The last row, **vLLM Runtime**, holds the whole section as JSON. Use it for `static_adapters`, which has no row of its own. Saving keeps every value that you do not change.

The router refuses to save a config that vLLM could never load: without a complete `vllm` section, with an unknown or invalid value, or with a GGUF file. It also refuses `mcp_enabled: true`, because [MCP is not available for vLLM](MCP). This includes switching an existing config to vLLM. An existing file then stays as it was. Saving does not check whether the model folder exists or matches the checksum.

To get the checksum of a model folder, run this inside the folder on the node:

```sh
find . -type f -printf '%P\n' | LC_ALL=C sort | while IFS= read -r file; do
  printf '%s\0%s\0%s\n' "$file" "$(stat -c %s "$file")" "$(sha256sum "$file" | cut -d' ' -f1)"
done | sha256sum | cut -d' ' -f1
```

Every file in the folder counts, and links are not allowed.

A config needs `backend_mode` and a `vllm` section:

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

The settings map to `vllm serve` options. `enable_chunked_prefill` emits `--enable-chunked-prefill` or `--no-enable-chunked-prefill`. `enable_extensible_kv_cache` emits `--enable-extensible-kv-cache` or `--no-enable-extensible-kv-cache` and needs vLLM 0.34.0; older releases exit on the unknown flag. When a boolean setting is left out, the router emits nothing and vLLM keeps its default. From 0.34.0 an unset `gpu_memory_utilization` means 1.0 with the extensible KV cache, sized from the memory free after warmup. When an image or voice lane shares the GPU and loads after the vLLM runtime, set `gpu_memory_utilization` or `enable_extensible_kv_cache: false`. On the CPU, `gpu_memory_utilization` is the share of the system memory that vLLM reserves. Unset, that is 92 percent, and the model does not start when less is free. Set a lower value such as 0.4.

### Model formats

vLLM loads models in Hugging Face format: a folder with `config.json`, the tokenizer and the weights, usually `*.safetensors`. The weights can be quantized in a format that vLLM reads itself, such as AWQ, GPTQ or FP8.

GGUF files need a plugin and work only in some cases, see [GGUF files](#gguf-files).

The router checks a config before it unloads the running model. It refuses a config that has no `vllm` section, leads to a GGUF file in the wrong place, sets a rejected option, or needs a permission that is turned off. This also applies to configs without `backend_mode` when vLLM is the global backend. The error names the config and what to change. Whether the files match `tree_digest` and `gguf.sha256` is checked later, after the running model was unloaded, because reading all weights takes long.

### GGUF files

GGUF support in vLLM is experimental and needs an NVIDIA GPU. `backend_mode: llama_sdcpp` and `kobold` run GGUF files on every device.

vLLM reads GGUF files with the separate package `vllm-gguf-plugin`. The router installs version 0.0.5 of it together with vLLM 0.36.0 for CUDA. It is loaded only for GGUF files, never for other models. If it cannot be added, vLLM is installed without GGUF support, and the **Nodes** tab shows the reason. A CUDA installation made with an older router version does not have the plugin: press **Change installation** and install CUDA again.

A GGUF file needs the `config.json` and the tokenizer of the original model. Put them in a folder of their own. The weights are not needed there:

```json
{
  "backend_mode": "vllm",
  "vllm": {
    "snapshot": {
      "repository": "Qwen/Qwen3-0.6B",
      "revision": "full-immutable-revision",
      "path": "/models/configs/qwen3-0.6b",
      "tree_digest": "digest of this folder"
    },
    "gguf": {
      "path": "/models/Qwen3-0.6B-Q4_K_M.gguf",
      "sha256": "SHA-256 of the GGUF file"
    },
    "runner": "generate"
  }
}
```

These are refused before the running model is unloaded:

| Refused | Why |
| --- | --- |
| Llama-type models. This includes Mistral models, whose files also say `llama` | The plugin loads their weights in the wrong order, so answers may be wrong |
| CPU and ROCm installations | The plugin has no CPU support and no ROCm package |
| Split files such as `-00001-of-00003.gguf` | The checksum covers one file. Merge the parts with `llama-gguf-split --merge` |
| Embeddings, images, speech and LoRA | Text generation only |

`"allow_incompatible_model": true` in the `vllm` section lets vLLM try a Llama-type model anyway. Its answers may be wrong. The log and a failed load say that the setting was used. It skips nothing else: checksums, rejected options and the other rows of the table still apply.

**If a GGUF file does not load:** the plugin names Qwen 2.5 and 3, Phi 3.5, GPT-2, StableLM, Gemma 3 and OLMoE as its tested models, and others may fail. Run the file with `backend_mode: llama_sdcpp` or `kobold`, or use the original model in Hugging Face format.

The local snapshot path and normalized tree digest identify immutable Hugging Face snapshot contents. Served names and static adapters become catalog aliases without changing snapshot identity.

The companion launches each runtime with `vllm serve`, as `python -I -m vllm.entrypoints.cli.main serve <snapshot path>`, bound to its private Unix-domain socket and pinned to one API server process. The deprecated `vllm.entrypoints.openai.api_server` module is no longer used, so the runtime needs a vLLM release that ships the `vllm serve` CLI module (0.7.3 or newer; `--runner` raises the practical floor further).

Typed settings cover common controls. Ordered `serve_args` retain upstream features that are not router-owned, including architecture, quantization, loader, reasoning parser, multimodal processor, speculative decoding, and local parallelism choices. Listener addresses, API keys, API server count, development mode, gRPC, Ray, remote data-parallel addresses, vLLM-Omni delegation, arbitrary middleware, unrestricted plugins, and similar router-bypassing options are rejected. A router-owned option is rejected in every form vLLM's parser accepts: `--name=value`, underscores for dashes, dotted JSON keys such as `--hf-overrides.architectures`, and unambiguous abbreviations such as `--trust-remote`.

`--enable-scale-out` is accepted. vLLM 0.30 registers the render endpoints, `/derender`, and `/inference/v1/generate` only when it is set. The router proxies the render endpoints listed in the API boundary below; `/derender` and `/inference/v1/generate` stay unreachable because the router does not allowlist them.

`max_num_active_seqs` (vLLM 0.31 and newer) caps how many sequences run at once, separately from `max_number_sequences`, and must not exceed it.

Remote code, per-request multimodal processor arguments (`trust_request_mm_kwargs`, vLLM 0.31 and newer) and external tool servers default to disabled. Both the router configuration and model configuration must explicitly enable their respective use; `--trust-remote-code` and `--trust-request-mm-kwargs` are also rejected in `serve_args`, so the typed fields are the only way to set them. Tool servers use explicit `host:port` entries; URLs, credentials, paths, queries, and comma injection are rejected.

### Converting a config

Once vLLM is installed on a node, the **Models** tab shows **Convert to vLLM** for its KoboldCpp and llama.cpp configs with a text model. The button creates a new config next to the old one, named `<old name>-vllm`. The old config and its model file are never changed. To undo a conversion, delete the new config.

The dialog offers two models for the new config:

| Choice | What happens |
| --- | --- |
| **Use the model file I have** | The new config uses the same GGUF file. vLLM also needs the `config.json` and the tokenizer of the original model. Name its Hugging Face repository, or upload the files. Only these small files are fetched, never the model. See [GGUF files](#gguf-files) for what vLLM can run |
| **Download a model** | Paste a Hugging Face link and press **Check**. The dialog shows the commit, the format, the size and the free space. **Download and create** starts the download, and the config is created once all files are complete and checked |

**The dialog lists every setting of the old config** as changed, lost, kept or not needed. Losses that change the answers, such as a LoRA, need a tick. Generation defaults move to `--override-generation-config`. The context size is lowered if the model allows less. Automatic tool calls, MCP servers and images with a GGUF file do not work in the new config.

**Incompatible model:** the dialog says so and names the reason if vLLM on this node cannot run the model. **Convert anyway** creates the config all the same. For a Llama-type GGUF file it also sets `vllm.allow_incompatible_model`. For a node without NVIDIA it does not help: the new config stays refused until vLLM for NVIDIA with GGUF support is installed.

**Which format fits?** The dialog explains this for the file of the config and for the device of the node:

| Format | Runs on |
| --- | --- |
| Original weights, not quantized | Every device |
| AWQ and GPTQ, 4-bit | NVIDIA, and CPU on amd64 |
| FP8, 8-bit | NVIDIA and AMD |
| compressed-tensors: INT8 | NVIDIA, and CPU on amd64 |
| compressed-tensors: packed 4-bit, NVFP4; NVIDIA ModelOpt | NVIDIA |
| GGUF | NVIDIA, experimental. Not for Llama-type models |
| bitsandbytes (bnb), MLX | Not with vLLM |

**Downloads** run in the downloader of the node, always at the commit that **Check** showed. The dialog can be closed: the **Models** tab shows the progress, and the **Downloads** tab can pause and resume it. A router restart continues the download. If it fails, **Resume** continues it, and the config follows. Cancelling leaves no config. If a complete copy of the same commit is already on the disk, it is used without a second download. A Hugging Face token from the dialog is kept in memory only. After a router restart, a restricted model needs the token from the downloader configuration, or a new conversion with the token.

**Memory on the CPU:** the dialog suggests a value for `gpu_memory_utilization`, because vLLM otherwise reserves 92 percent of the system memory.

**Where the files are:**

- Config and tokenizer: `<vllm.data_dir>/model-files/<checksum>`, one folder for each set. Two GGUF files in one folder therefore never share a wrong tokenizer.
- Downloaded models: the storage of the downloader, in `.snapshots/<owner>/<name>/<commit>`.

Deleting a config keeps these files. Lending links, guardian settings, benchmarks and statistics stay with the old config.

Creating a config this way needs the same access as saving one or starting a download. The requests are in the [API Reference](API-Reference#vllm-config-conversion).

### How long a model may take to start

Large models can take many minutes to load. The router waits as long as vLLM makes progress:

- A start ends with an error when vLLM writes nothing new for 10 minutes. Repeated messages that differ only in the time do not count as progress.
- After 2 hours a start ends in any case.
- A crash is reported at once.

The error contains the last output of vLLM. The time limit of the request that caused the load does not end the start. When a load is cancelled, vLLM is stopped. Checking the files before the start is not part of these limits. It takes about 10 seconds for 5 GB on a fast disk.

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
