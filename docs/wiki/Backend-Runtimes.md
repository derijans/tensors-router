# Backend Runtimes

The **Backends** tab of the WebUI installs, updates and switches KoboldCpp, llama.cpp, stable-diffusion.cpp and whisper.cpp while the router runs. You can go back to an earlier version at any time. vLLM is installed on the **Nodes** tab, see [vLLM](vLLM#installing-vllm). Its install settings can be changed there once management is turned on here.

It is off until an admin turns it on. Until then, everything works as described in [Backends](Backends#downloads-and-updates).

## Turn it on

1. Open **Backends**. On a master, choose the node first. Each node has its own switch.
2. Click **Turn on**. The dialog lists the binaries, settings and sources that are copied from `config.yaml` to the database of this node.
3. Confirm. Running requests and loaded models are not touched, and `config.yaml` is not changed.

If the WebUI asks for an admin token, see [Who may change backends](#who-may-change-backends).

From now on:

- the backend binaries and settings come from the database, not from `config.yaml`
- backends are no longer updated at router start, even with `updates.enabled: true`; you install updates with a click
- your existing binaries appear in the history as **Existing file**; they stay where they are, and the tab never deletes them

## Update a backend

1. Click **Check for update**. The router also checks every 24 hours.
2. Click **Install and use**. The dialog names the version, the files with their SHA-256, and whether the build is signed.
3. To install without switching, choose the build under **Other builds** and turn off **Use it after the install**. Later, open **History** and click **Use this version**.

A switch never cuts off a running request. The router starts the new program once for a test, waits until running requests are finished, and then switches. New requests wait meanwhile. If the test fails, the old version keeps running.

A broken version can still pass this test and fail when a model is loaded. Go back to the old version then.

**Other builds** lists the builds of the last releases, for example another CUDA version. You need it when the tab says **Choose a build** because the version of the GPU driver is unknown.

### KoboldCpp with ROCm

The normal KoboldCpp releases have no ROCm build. The project publishes it as a rolling build: one file that is replaced from time to time. On a Linux x64 node, **Other builds** always lists it next to the builds of every release, marked **Rolling build** and with the date of the file. It is recommended when the router detects an AMD GPU with ROCm.

- The version contains the date and the start of the SHA-256, for example `rolling-2026-12-23-03e1d4f8`, so two rolling builds have different names and folders.
- **Check for update** compares the SHA-256. While a rolling build is in use, the router checks for a newer file of this build, not for normal releases.
- It is not signed, so every install asks for a confirmation.
- The build brings its own ROCm libraries. It is about 600 MiB.

### Builds that need more files

Some CUDA builds come as two archives: the program, and the CUDA libraries of NVIDIA. The router installs both together. When a release has only the first archive, the build is marked **Needs extra steps**. You can still choose it. A dialog then names the missing files and what to do:

1. Check again later, or choose an older release that has both archives.
2. Or install the CUDA Toolkit of that version on the node and restart the router, so that it finds the new libraries.
3. Or put the named libraries next to the program, pack everything into one archive, and use **Upload**.

**Install anyway** installs the build as it is. That is enough when the libraries are already on the node. Otherwise the build does not start, or it runs without the GPU. If the test start fails because of a missing GPU library, the message shows the same steps.

The Linux CUDA build of stable-diffusion.cpp and the CUDA builds of whisper.cpp contain these libraries already.

## Go back to an earlier version

1. Open **History** of the backend.
2. Click **Use this version** next to the earlier version.
3. To free disk space, click **Delete files** next to the version you no longer need. Its record stays in the history. To use it again, install it again.

The version in use cannot be deleted.

## Sources and trust

| Source | What you enter | Shown as |
| --- | --- | --- |
| Official | Nothing | **Signed**, or **GitHub checksum, not signed** |
| GitHub repository | `https://github.com/<owner>/<repository>`, optionally a file name pattern | **GitHub checksum, not signed** |
| Direct link with a SHA-256 | An `https` link and the SHA-256 of the file | **Checksum from an admin, not signed** |
| Direct link without a SHA-256 | An `https` link | **Not checked** |
| Upload | The file | **Uploaded, not signed** |

- **Signed:** version, size and SHA-256 come from the signed feed of this project. The feed holds CPU builds and the full KoboldCpp build.
- **Not signed:** GPU builds of llama.cpp, stable-diffusion.cpp and whisper.cpp usually come straight from GitHub. The router compares the SHA-256 that GitHub publishes, but only GitHub vouches for the file, so you have to confirm each install.
- If the signed feed cannot be read or its signature is wrong, the check fails. The router does not switch to GitHub by itself then. See [Trusted Updates](Trusted-Updates#order-of-sources).

### Direct links

The SHA-256 of a direct link is optional:

- **With a SHA-256,** the router installs only the file that has it. Use this for a file that never changes.
- **Without one,** nothing vouches for the file, and whoever controls the link decides which program runs on the node. Every install therefore asks you to confirm that. The router calculates the SHA-256 of the file and shows it in the history. Use this for a link whose file is replaced from time to time, for example `https://github.com/LostRuins/koboldcpp/releases/download/rocm-rolling/koboldcpp-linux-x64-rocm`.

**Check for update** tells you whether the file behind the link changed. For a file of a GitHub release the router compares the SHA-256 that GitHub publishes. For other links it compares what the server says about the file: size, `ETag` and `Last-Modified`. If the server says nothing useful, the tab says that too. Links are checked only when you click the button.

**Install from link** can be used again at any time. If the file is the same as an installed one, nothing is added and the backend is not restarted. If it is new, it gets its own version with its date and the start of its SHA-256, and the old one stays in the history.

HTTPS, the size limit, the refusal of internal addresses and the check of the program apply to every link, with or without a SHA-256.

Links in `config.yaml` (`updates.*_url`) still need their SHA-256, because those installs run at router start and nobody is there to confirm them.

## Upload your own build

Click **Upload** and choose a `.zip`, `.tar.gz` or `.tgz` archive, or a single program.

- Upload the program together with its libraries as one archive. `llama-server` alone usually does not start.
- The archive must contain the program under its usual name: `koboldcpp`, `llama-server`, `sd-server` or `whisper-server` (with `.exe` on Windows). The folder inside the archive does not matter.
- The program must be built for the operating system and CPU of the node.
- A file may have up to 8 GiB.
- An upload never switches by itself. Click **Use this version** afterwards.

You can also upload to another node from the WebUI of the master. The master passes the file on and does not store it.

## Settings

**Settings** of a backend changes its arguments and start options. **Save** applies them at the next start of the backend. **Save and restart** waits for running requests and restarts it now. If KoboldCpp does not start with the new settings, the old ones return; with a dynamic port the router tries three times first, which can take a few minutes with the large CUDA build. The other three start only with the next model, so a wrong argument shows up there.

### Start a backend through your own program

`wrapper_path` names a program that the router starts instead of the backend. Use it to set environment variables, or to choose another program for certain models.

- The wrapper gets exactly the arguments that the backend would get.
- The environment variable `TENSORS_ROUTER_BACKEND_PROGRAM` holds the full path of the selected backend program. Use it instead of a fixed path, so the wrapper keeps working after an update or a switch.
- Library path and working directory are those of the selected backend.
- It applies to every start of this backend, also to [separate runtimes](Backends#separate-runtimes).

A wrapper for llama.cpp on Linux that keeps embedding models and one small model on the CPU, with another `llama-server` for them:

```bash
#!/bin/bash
program="$TENSORS_ROUTER_BACKEND_PROGRAM"

case "$*" in
  *embedcpu*|*Gemma-4-E2B-*)
    program="/opt/llama-cpu/llama-server"
    export LD_LIBRARY_PATH="/opt/llama-cpu"
    export CUDA_VISIBLE_DEVICES=""
    ;;
esac

exec "$program" "$@"
```

Make it executable with `chmod +x`, and enter its full path under **Settings**.

- End a script with `exec`. The backend then replaces the script. A wrapper that starts the backend and waits for it works too: the router stops both.
- The wrapper must run as long as the backend. When it ends, the router also ends what it started. Do not start the backend in the background, in a container or as a service.
- **Windows:** the wrapper must be an `.exe`. `.cmd` and `.bat` files are refused, because `cmd.exe` would change the arguments. PowerShell scripts cannot be started directly either. Use a small program that starts the backend, for example in Go or C#.
- A file that is missing or not executable is refused when you save, and named when the backend starts.
- The checks of the installed files and the test start use the backend itself, not the wrapper. Your wrapper is not checked.
- The tab shows **Wrapper** on the card of the backend while one is set.

The setting is also a key in `config.yaml`, for example `llama.wrapper_path`. Whoever can change it can run programs on the node, so it needs an admin token like every other change.

Addresses, data folders and the default backend mode under **General settings** need a router restart. The tab says so.

Arguments that would open a backend to the network (`--host`, `--port` and similar) and arguments that contain a secret (`--api-key`, `--hf-token`) are refused. See [Configuration](Configuration#backend-settings-in-the-database).

The vLLM install settings, such as `vllm.allow_unverified_install`, are stored with the other settings and are changed on the **Nodes** tab: **Install vLLM**, then **Install settings**.

## Turn it off

Click **Turn off**. The binaries and settings of `config.yaml` apply from the next start of each backend. The database values and the installed files stay, so turning it on again continues where you left off.

If the WebUI is not reachable, set this in `config.yaml` and restart the router:

```yaml
backend:
  force_disable_backend_management: true
```

The tab then shows **Locked** and cannot change anything on this node. A master cannot override it.

Before you go back to a router version without this feature, remove `backend.force_disable_backend_management`, `backend.management_dir` and every `wrapper_path` from `config.yaml`, because older versions refuse unknown keys. They ignore the new data in the database and use `config.yaml`.

## Who may change backends

Whoever can change backends can run programs on the node. Every change therefore needs an admin token, also with the `trusted_lan` profile.

- **`secure` profile:** after the login, the WebUI uses `router.token`, which must be an admin token.
- **`trusted_lan` profile:** the WebUI asks for the token. It is kept only until you log out or reload the page.
- **No admin token yet:** create one on the **Security** tab with the role `admin`. Do this before others can reach the router: as long as there is none, everybody in the network can create the first one.
- **Other nodes:** a master manages its slaves with the cluster token. Use HTTPS between nodes, otherwise the token can be read on the network. The tab warns about this.

- **Slaves:** a slave gets its first admin token from the master (Security tab, node selected) or with `tensors-router security token create`.

`trusted_lan` still lets everybody in the network change models and their configurations. Use the `secure` profile if you do not trust every device in the network. See [Security and Reverse Proxy](Security-and-Reverse-Proxy#backend-runtimes).

## Where the files are

Installed backends are in `backend.management_dir`, or in `cluster.store_dir/backends` when it is empty. Every version has its own folder. Do not change files there: the router compares them with the recorded hash at every start and refuses a version that was changed. See [Folder for managed backends](Configuration#folder-for-managed-backends).

For containers, see [Deployment](Deployment#managed-backends-in-containers). For problems, see [Backend runtimes: common problems](Testing-and-Troubleshooting#backend-runtimes-common-problems). Scripts can use the same functions through the [API](API-Reference#backend-runtimes).
