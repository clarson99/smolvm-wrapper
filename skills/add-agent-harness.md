# Add an agent harness

How to add a new AI coding agent harness (for example `goose`, `aider`, `claude`)
to the smolvm wrapper, so it runs inside the per-directory microVM with its
configuration and state mounted from the host.

## Design rule

Config directories live on the **host** and are mounted read-write into the VM
via `config/mounts.conf`. Provider credentials and API keys are forwarded as
secrets via `config/env.list`. The VM image is shared and each machine's overlay
is disposable, so **only the mounted host directories persist** — this is what
lets a user log in to an LLM provider once on the host and never reconfigure it
per VM.

## The 4 supported agents today

| Agent | Launcher | Installed from | Config/state on the host (mounted into the VM) |
| --- | --- | --- | --- |
| pi | `pi` | npm `@earendil-works/pi-coding-agent` | `~/.pi` |
| opencode | `oc` | npm `opencode-ai` | `~/.config/opencode`, `~/.local/share/opencode`, `~/.local/state/opencode`, `~/.cache/opencode` |
| omp | `omp` | GitHub release binary | `~/.omp` |
| maki | `maki` | GitHub release binary | `~/.config/maki`, `~/.local/share/maki`, `~/.local/state/maki`, `~/.cache/maki`, `~/.local/logs/maki` |

## Checklist

### 1. Confirm the harness and its command

- Pick the launcher name the user types (the existing ones: `pi`, `oc`, `omp`, `maki`).
- Confirm the real binary and how it installs (npm, GitHub release, Homebrew, …) and how to pin a version.

### 2. Check the docs for every config/state directory

Read the harness's official docs and find **every directory it reads or writes**
that must survive VM recreation. Look specifically for:

- a hidden `~/.<name>` directory (`~/.omp`, `~/.pi`, …);
- XDG config/data/state/cache directories (`~/.config/<name>`, `~/.local/share/<name>`, `~/.local/state/<name>`, `~/.cache/<name>`);
- non-standard directories such as `~/.local/logs/<name>`;
- environment variables that relocate them (`PI_CONFIG_DIR`, `PI_CODING_AGENT_DIR`, `XDG_*_HOME`, …).

Separate the things that must persist (auth tokens, provider config files such as
`providers.toml`, saved sessions, keybindings) from disposable scratch (compile
caches — often still worth mounting so they do not refill on every launch).

Record one doc URL per path: the matching `config/mounts.conf` entry must cite
where it was found.

### 3. Add the host mounts to `config/mounts.conf`

Add one `HOST | GUEST | MODE` entry per directory under a comment that names the
agent and links the docs where the paths were found:

```
# goose — config dir. Docs: https://block.github.io/goose/docs/getting-started/installation/
~/.config/goose         | .config/goose            | rw
~/.local/share/goose    | .local/share/goose       | rw
```

Rules:

- Host path on the left, guest path on the right. Guest paths are relative to the guest home (`/home/dev`) unless absolute.
- Mount the containing directory, not files — virtiofs does not support single-file mounts.
- `rw` directories are created on the host if missing; `ro` directories are skipped when absent.
- Never add `~/.ssh` — SSH agent forwarding (`--ssh-agent`) is used instead.

### 4. Forward provider secrets in `config/env.list`

Add every host environment variable the harness reads for providers (API keys,
base URLs, tokens). Only variables already set on the host are forwarded, via
`smolvm --secret-env`.

### 5. Install the harness in `build/provision.sh`

Add a step that installs the binary into the guest image, pinning a version via an
environment override (resolve `latest` the same way `omp` and `maki` do).

### 6. Pass the version override in `build/build-image.sh`

Add the version variable to the `exec_env` list so `GOOSE_VERSION=… svm build` works.

### 7. Route the agent in `bin/smolvm-agent`

Add the alias to the `case` statement, and update the usage string and the
"unknown agent" error.

### 8. Register the launcher in `profile.sh`

Add the shell function and add the name to the `unalias` line.

### 9. Update `bin/svm` help text

Add the new launcher to `usage()` and to the "no VMs" / "first launch" messages
(`cmd_ls`, `cmd_status`).

### 10. Update `README.md`

Add the command to the Commands table, the mounted-host-directories list, the
header line naming the agents, and the Layout tree.

### 11. Rebuild and reset the VMs

```sh
svm build          # republish the image with the new harness
svm rm --all       # (or svm reset per directory) so VMs pick up the new image
```

New `config/mounts.conf` entries do not need this: a stopped VM's mounts are
reconciled from `mounts.conf` on its next launch.

Then launch the agent in a project directory and confirm it starts and reads the
host-mounted configuration.

## Reference: where each agent documents its directories

- pi — https://docs.earendil.com/pi/latest/configuration (`~/.pi/agent`, relocated by `PI_CODING_AGENT_DIR`)
- opencode — https://opencode.ai/docs/config · https://opencode.ai/docs/troubleshooting (global config + XDG data/state/cache/logs)
- omp — https://omp.sh/docs/settings · https://omp.sh/docs/env (everything under `~/.omp`; XDG relocation is opt-in)
- maki — https://maki.sh/docs/configuration/#directory-layout (XDG config/data/state/cache/logs)