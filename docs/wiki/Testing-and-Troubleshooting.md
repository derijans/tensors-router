# Testing and Troubleshooting

## Project checks

Run the Go test suite:

```sh
go test ./...
```

Run the WebUI checks:

```sh
cd webui
npm ci
npm run check
```

The WebUI check runs the package audit, lint, tests, and production build.

Release CI also runs race tests, `govulncheck`, container manifest checks, and vulnerability scans for every Alpine and glibc image on amd64 and arm64. Archive upload and multi-architecture image publication depend on those scan jobs. A signed vLLM hardware profile has additional platform-gated checks: exact dependency installation, import and serving smoke tests, Python dependency audit, runtime vulnerability scan, and an OCI container scan where applicable on the matching platform or vendor runner. A failed, stale, partial, or unavailable hardware gate prevents profile publication.

## vLLM cannot be installed

Look at the vLLM panel of the node on the **Nodes** tab:

- `companion_missing`: the `tensor-router-vllm` executable is not beside the router or at `vllm.binary_location`.
- `unsupported`: there is no companion for this platform.
- `failed`: the panel shows the cause, and you can try again.
- `ready` with "The last install failed": the earlier installation still works.

Causes that the install dialog names:

| Message | What to do |
| --- | --- |
| Installing from public package indexes is turned off | [Allow unverified installs](vLLM#allowing-unverified-installs) |
| Needs glibc 2.39 or newer | CPU packages need Ubuntu 24.04, Debian 13 or newer. CUDA and ROCm work with older systems |
| Needs `libnuma.so.1` | Install `libnuma1` (Debian, Ubuntu) or `numactl-libs` (Fedora, RHEL) |
| Needs `g++` | vLLM compiles code on the CPU when it loads a model. Install `g++` (Debian, Ubuntu) or `gcc-c++` (Fedora, RHEL). vLLM images up to v0.8.0 do not contain it; use a newer image |
| Not enough free space | Free space in `vllm.data_dir`. During a change the old installation is still there |
| This router installs vLLM 0.36.0 for CPU | Clear `vllm.unverified_vllm_version` |
| The router on the node is too old | Update the router on that node |
| No solution found when resolving dependencies | Clear `vllm.unverified_extra_index_url`, or check that your mirror has all packages |

**An admin token is asked for:** starting and cancelling need one in every security profile.

**"Installed, not proven to serve":** the install worked, but no model was run. See [vLLM](vLLM#what-not-proven-to-serve-means).

**Signed and pinned profiles:** an accelerator detected without its required host driver, SDK, device permission, compiler, container engine, or privileged OS package does not fall back to CPU. Satisfy the reported prerequisite and retry initialization. The companion never installs host prerequisites. On Windows, run the Linux suite in WSL 2; native Windows is unsupported.

**A model does not finish loading:** the error says whether vLLM crashed, wrote nothing new for 10 minutes, or was not ready after 2 hours, and contains its last output. See [How long a model may take to start](vLLM#how-long-a-model-may-take-to-start).

**Convert to vLLM is missing on the Models tab:** it appears only for KoboldCpp and llama.cpp configs with a text model, and only if vLLM is installed and ready on the node of the config.

An install never starts on its own, except that an interrupted one continues after a router restart. Model load remains offline and returns `backend_not_initialized` until vLLM is installed.

## Local KoboldCpp smoke test on Windows

Requirements:

- `bin\koboldcpp-nocuda.exe`
- at least one `.kcpps` configuration in `.kcpps`
- the model files referenced by that configuration

Build and run one request:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-windows.ps1
powershell -ExecutionPolicy Bypass -File .\scripts\test-koboldcpp.ps1 -Model model-id
```

The script validates the selected configuration, creates an isolated runtime under `data-smoke`, starts the router and CPU-only KoboldCpp, checks `/v1/models`, sends one chat request, and stops both processes.

Use `-KeepRuntime` to retain the generated configuration and backend log.

## Manual Windows standalone node

Start one standalone node:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\start-koboldcpp-router.ps1 -NodeId local -RouterPort 18080 -BackendPort 15001 -EmbeddingsBackendPort 15004
Invoke-RestMethod http://127.0.0.1:18080/v1/models
```

The launcher prints the matching shutdown commands. Use `-Wait` to keep its terminal attached.

## One-machine Windows cluster

The local launcher can run a master and multiple slaves on one Windows machine. Every node gets a separate router port, backend port, PID, log, and store under `data-manual\{node-id}`. Pass `-NodeRoot` to place a node outside the repository, `-AssetRoot` to point at the binaries and backends when they live elsewhere, and `-SharedDir` to choose where peer asset transfers land. `-NoPublicURL` starts a master without `cluster.public_url` for cluster asset tests.

Start the master:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\start-koboldcpp-router.ps1 `
  -NodeId master `
  -Role master `
  -RouterPort 18080 `
  -BackendPort 15001 `
  -EmbeddingsBackendPort 15004 `
  -WebUIPort 18443 `
  -BackendUIPort 18444 `
  -SlaveURL http://127.0.0.1:18081 `
  -ClusterToken local-cluster-token `
  -IncludeDownloader
```

Start a slave with different ports:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\start-koboldcpp-router.ps1 `
  -NodeId slave-1 `
  -Role slave `
  -RouterPort 18081 `
  -BackendPort 15002 `
  -EmbeddingsBackendPort 15005 `
  -ClusterToken local-cluster-token `
  -MasterURL http://127.0.0.1:18080
```

Verify the master registry:

```powershell
Invoke-RestMethod http://127.0.0.1:18080/router/v1/models
```

Confirm that the slave appears in the returned model records and reports an available node before sending inference through the master. The launcher prints shutdown commands and supports `-Wait` when the terminal should remain attached.

Use `-DownloaderStorageRoot` with `-IncludeDownloader` to test a mounted or remote destination. `-DownloaderStateDir` can keep temporary staging local; relative values resolve from the generated node configuration directory.

## Basic API checks

List text models:

```sh
curl http://127.0.0.1:8080/v1/models
```

List image models:

```sh
curl http://127.0.0.1:8080/sdapi/v1/sd-models
```

Inspect the full registry:

```sh
curl http://127.0.0.1:8080/router/v1/models
```

For a cluster, send these requests to the master and confirm remote model records report an available node.

## WebUI reports `Scheme missing.`

`router.url` is not a complete URL. Use an HTTP or HTTPS origin, such as:

```yaml
router:
  url: "http://127.0.0.1:8080"
```

Leave `router.url` empty when the WebUI should manage the router process.

## WebUI certificate warning

The generated certificate is self-signed. Accept it for local testing or configure trusted certificate and key files.

If the browser-facing name or address is missing from the certificate, add it to `server.cert_hosts` and regenerate the local certificate state.

## Backend does not start

Check:

- the configured executable path
- execute permission on Linux
- archive extraction layout relative to `binary_path`
- backend log files when `logging.backend_logs_to_disk` is enabled
- whether an `extra_args` value conflicts with managed host or port settings
- whether the error names a backend port as already in use: the router now probes the port immediately before spawning and fails fast with that message, instead of the process silently failing to bind and the router waiting out the full health-check timeout

Kobold mode starts its process during router startup. Split backend processes start only after a matching model is selected.

During a model load, the router keeps the final 256 KiB of combined backend stdout and stderr in memory. If the backend exits or never becomes ready, `tensor-router-webui` writes this sanitized diagnostic to its stderr, including the node, backend, and exit status. The diagnostic is forwarded through cluster nodes for that load only, then discarded after a successful load; it is never returned to the browser. Disk logging remains optional and, when enabled, receives the same backend output.

## Backend runtimes: common problems

| What you see | Why | What to do |
| --- | --- | --- |
| "a library the program needs is missing or does not fit" | The program was uploaded without its libraries, or a CUDA or ROCm runtime does not fit | Upload the program and its libraries as one archive, or choose another build |
| "this system cannot start programs of this kind" | The build is made for another kind of Linux, for example glibc on Alpine | Use a build made for this system; see [Managed backends in containers](Deployment#managed-backends-in-containers) |
| **Needs extra steps** on a build | The release lacks the archive with the CUDA libraries | Choose the build to see the steps; see [Builds that need more files](Backend-Runtimes#builds-that-need-more-files) |
| "The server does not say whether the file changed" | The server behind a direct link sends no size, `ETag` or date that could be compared | Click **Install from link**. If the file is the same, nothing is added |
| "the wrapper cannot be started" | The file in `wrapper_path` is missing, not executable, or a script without a usable first line | Correct the file or the path; see [Start a backend through your own program](Backend-Runtimes#start-a-backend-through-your-own-program) |
| Files changed | A file in the folder of an installed version was changed, added or removed, for example by a virus scanner | Install this version again, or use another one from the history |
| Deleting files does not finish on Windows | Another program still has a file open | Close it and click **Delete files** again. The router also tries again at its next start |
| "GitHub allows no further requests from this address until ..." | GitHub allows 60 requests per hour for each address | Wait until the time shown. Installed backends are not affected |
| The check fails because of the signed feed | The feed is not reachable, expired or not signed correctly | Check the internet access and the clock of the node. The router does not switch to GitHub by itself |
| The switch waits for a long time | A running request has to finish first, up to `limits.drain_timeout` | Wait, or click **Cancel**. The old version stays in use |
| "not enough free space" | The archive, its unpacked files and a reserve of a tenth must fit | Delete the files of old versions, or move `backend.management_dir` |
| The router stops at start and names a backend setting | A stored setting conflicts with `config.yaml` | Correct `config.yaml`, or set `backend.force_disable_backend_management: true` |

## Model is missing

Check that:

- `models.config_dir` exists
- the file has a `.kcpps` extension
- the file name stem matches the requested model ID
- the configuration has fields for the requested capability
- referenced assets are available on the selected node

Open the Models tab or request a full inventory when file hashes and asset resolution need to be refreshed.

## Streaming stalls behind a proxy

Disable proxy response buffering and increase read and send timeouts. Streaming uses server-sent events rather than WebSockets.

## Cluster node is unavailable

Check the shared cluster token, the slave's `public_url`, the master's `slave_urls`, and network access in both directions.

The master rejects registration from node URLs that are not configured. Lane-specific backend health also determines whether a model can receive a request.
