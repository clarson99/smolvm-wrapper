# smolvm-wrapper

`svm` runs AI coding agents (`pi`, `opencode`, `omp`, `maki`) safely inside a [smolvm](https://github.com/smol-machines/smolvm) microVM, with only your current directory and a short whitelist of agent config directories mounted from the host.

It is a single Go binary. Each working directory gets its own persistent smolvm VM, one per profile. Typing `pi`, `oc`, `omp`, or `maki` creates (or starts) that profile's VM and runs the agent harness inside it.

## Requirements

- `smolvm` on `PATH` (`brew install smol-machines/tap/smolvm`)
- `go` (only to build `svm` from source)
- `zsh`, `bash`, or `fish`

## Setup

1. Build and install the `svm` binary:

   ```sh
   task build        # compiles ./svm
   task install      # copies it to ~/.local/bin/svm
   ```

   (`~/.local/bin` must be on your `PATH`. Alternatively, `go build -o svm .` and copy `./svm` anywhere on `PATH` manually.)

2. Add shell setup to your rc file:

   ```sh
   # ~/.zshrc (or ~/.bashrc / ~/.profile for bash)
   source <(svm auto-complete zsh)
   source <(svm shell-source zsh)
   ```

   `svm shell-source` defines one launcher function per configured profile (so `pi`, `oc`, `omp`, `maki` each run their profile's `SVM_DEFAULT_EXE` inside the VM) plus `svm*` aliases. Use `bash` or `fish` instead of `zsh` as appropriate.

3. Build the VM image(s):

   ```sh
   svm build
   ```

   This creates a temporary smolvm VM from `debian:12`, installs common developer tooling plus Go, Rust, Python, and Node.js via [mise](https://mise.jdx.dev), installs the agent harnesses (pi, opencode, omp, maki), packs it, and removes the build VM. It publishes one image per profile (`~/.local/share/svm/images/svm-<profile>.smolmachine`).

4. Run an agent from any project directory:

   ```sh
   cd ~/projects/my-app
   pi            # pi inside the VM for this directory
   oc            # opencode inside the VM for this directory
   omp           # omp inside the VM for this directory
   maki          # maki inside the VM for this directory
   ```

The first launch bootstraps `~/.config/svm/config.yaml` and `~/.config/svm/provision/default.sh` if they don't exist.

## Commands

| Command | Description |
|---|---|
| `svm` | Start this directory's VM and run `SVM_DEFAULT_EXE` in it (alias of `svm sh`) |
| `svm sh bash` | Open a login bash shell in this directory's VM |
| `svm exec <cmd...>` | Run a command in this directory's VM |
| `svm <profile>` | Launch a named profile's `SVM_DEFAULT_EXE` in this directory's VM (e.g. `svm omp`) |
| `svm build [profile]` | Build/rebuild a base image; with no arg, builds the default image |
| `svm images` | List local images |
| `svm vms [--all]` | List local VMs (managed by `svm` by default; `--all` lists every smolvm machine) |
| `svm disks [--all]` | Show each VM's on-disk usage plus the shared image size |
| `svm ls [--all]` | List images, VMs, and disk usage in one view |
| `svm status [name]` | Show this directory's VM status (or a named VM) |
| `svm stop [name\|--all]` | Stop this directory's VM, a named VM, or all managed VMs |
| `svm rm [name\|--all]` | Delete this directory's VM, a named VM, or all managed VMs |
| `svm clean` | Delete non-running managed VMs (running ones are skipped) |
| `svm reset` | Delete this directory's VM so it is recreated from the current image on next launch |
| `svm config [profile]` | Print the effective config for the default (or a named) profile |
| `svm config defaults` | Print built-in defaults (no config file, no env) |
| `svm config validate` | Validate `~/.config/svm/config.yaml` |
| `svm profile` | List defined profiles |
| `svm auto-complete <shell>` | Print a completion script (`bash\|zsh\|fish`) |
| `svm shell-source <shell>` | Print a script defining launcher functions and aliases (`bash\|zsh\|fish`) |
| `svm help` | Show usage |

Aliases defined by `svm shell-source`: `svmbuild`, `svmclean`, `svmdisks`, `svmimages`, `svmls`, `svmstatus`, `svmsh`, `svmstop`, `svmrm`, `svmreset`.

The host's native binaries remain available via `command pi`, `command omp`, `command opencode`, `command maki` if you need to bypass the VM.

## What is mounted

On first launch in a directory, the VM is created with:

- **Current working directory** — read-write, mounted at the same absolute path inside the VM, so paths and git operations match the host.
- **Agent config/state directories** from the `MOUNTS` list in `~/.config/svm/config.yaml` (each entry is `[host, guest, rw|ro]`; guest paths are relative to the guest home unless absolute). Defaults:
  - `~/.agents` → `.agents` (shared Agent Skills; all four agents discover `~/.agents/skills/<name>/SKILL.md`)
  - `~/.claude` → `.claude` (shared provider config the agents import)
  - `~/.config/git` → `.config/git`, `~/.config/gh` → `.config/gh` (git and GitHub CLI credentials)
  - Named profiles add their own: `pi` mounts `~/.pi`; `omp` mounts `~/.omp`; `opencode` mounts `~/.config/opencode`, `~/.local/share/opencode`, `~/.local/state/opencode`, `~/.cache/opencode`; `maki` mounts the equivalent `~/.config/maki` … `~/.local/logs/maki`.
- **Git identity** — `~/.gitconfig` is copied into the VM on creation, and `user.name`/`user.email` are also passed as environment variables.
- **SSH agent** — forwarded when `SSH_AUTH_SOCK` is set (unless `SVM_SSH_AGENT` is `off`); private keys are never copied into the VM.
- **Secrets** — host environment variables listed in `FORWARD_ENV_VARS` (API keys, tokens) are forwarded per launch via `smolvm --secret-env`, so values are never persisted in the machine record.
- **Network** — enabled with `--net` by default; restrict it via `SVM_NET_FLAGS`.

The guest runs as `$USER` (uid/gid 1000) with passwordless `sudo`; the account name and home are configurable via `SVM_GUEST_USER` / `SVM_GUEST_HOME`. The image ships Node.js, Python 3, Go, Rust, and `task`/`uv` (installed via [`mise`](https://mise.jdx.dev)), build tools, git/gh, the Notion CLI (`ntn`), ripgrep, fd, bat, jq, tmux, fzf, etc.

Git over HTTPS in the guest uses `gh auth git-credential` with the forwarded `GH_TOKEN`/`GITHUB_TOKEN` or the mounted `~/.config/gh`.

### Safety notes

- Only `$PWD` and the explicit `MOUNTS` entries are visible to the agent. Everything else in your home directory (including `~/.ssh`, keychains, other projects) is outside the VM.
- Launching an agent from `$HOME` (or an ancestor of it, like `/`) is refused because it would mount your whole home directory. Override with `SVM_ALLOW_HOME_MOUNT=1` if you really want that.
- Config directories are mounted read-write because the agents store credentials and sessions there. Change the third element of a `MOUNTS` entry to `ro` for read-only mounts.
- Adding, removing, or changing a `MOUNTS` entry applies to an existing stopped VM on its next launch (`svm exec`, an agent launcher, or `svm sh`); a running VM picks it up after `svm stop` and the next launch.
- The agents still have full network access by default and can modify the mounted directories and your current project — the VM boundary protects the rest of the host.

## Configuration

Everything lives in a single YAML file, `~/.config/svm/config.yaml`, under a top-level `svm:` block:

- `SVM_DEFAULT_EXE` — the binary an unnamed `svm` / `svm sh` launch runs (default `bash`).
- `SVM_CPUS` / `SVM_MEMORY` — resources given to each machine.
- `SVM_NET_FLAGS` — flags passed to `smolvm machine create` (default `--net`).
- `SVM_SSH_AGENT` — `auto` (forward when `SSH_AUTH_SOCK` is set), `on`, or `off`.
- `SVM_EXTRA_FLAGS` — extra `smolvm machine create` flags (space separated).
- `SVM_PROVISION_SCRIPTS` — shell scripts run (concatenated, as root) when building this profile's image.
- `SVM_IMAGE_NAME_PREFIX` — prefix for published images (default `svm`).
- `SVM_GUEST_USER` / `SVM_GUEST_HOME` — account name and home inside the guest.
- `SVM_BASE_IMAGE` — base image used by `svm build` (default `debian:12`).
- `MOUNTS` — host directory whitelist (`[host, guest, rw|ro]`).
- `FORWARD_ENV_VARS` — host environment variable names forwarded as secrets.
- `PROFILES` — named profiles (`- name: { ... }`) that override any of the keys above.

`svm config` prints the resolved effective config for a profile; `svm config defaults` prints the built-in defaults.

Single-value keys can be overridden in your shell (as environment variables before launching). Build-time package versions can be pinned the same way:

```sh
SVM_MEMORY=4096 pi
SVM_NET_FLAGS="--net --block-private" pi
OMP_VERSION=19.8.14 PI_VERSION=1.11.0 GH_VERSION=2.108.0 NTN_VERSION=0.23.38 SMOLVM_VERSION=1.2.3 svm build
```

## Lifecycle

- VMs are persistent per working directory and profile, named `svm-<profile>-<dirname>-<hash>`. They stop automatically when the launched agent (`pi`, `oc`, `omp`, `maki`, or `svm <profile>`) exits, and start on demand next time. Installed packages/tool state lives in each VM's overlay, while agent config/sessions live in the mounted host directories. `svm sh bash` / `svm exec` leave the VM running until you run `svm stop`.
- Changing `MOUNTS` is picked up automatically on the next launch of a stopped VM: mounts are reconciled before it starts. A still-running VM keeps its mounts until it stops (`svm stop`) and is relaunched.
- After rebuilding an image (`svm build`), existing VMs keep their old image. Run `svm reset` in that directory (or `svm rm --all`) so the next launch recreates it.
- `svm vms` shows each managed VM and its working directory; `svm vms --all` also shows other smolvm machines. `svm ls` combines images, VMs, and disk usage in one view.
- Images are published as `~/.local/share/svm/images/<prefix>-<profile>.smolmachine`. Only the `.smolmachine` sidecar is kept (the pack stub binary is discarded).

## Layout

```
main.go                          entry point
internal/cli/                    command dispatch, help, shell-source, completion
internal/config/                 config.yaml load/override/validation, bootstrapping
internal/machine/                VM create/start/stop/exec/list, mount reconciliation
internal/smolvm/                 smolvm CLI runner
internal/buildimg/               `svm build` provisioning and image publishing
internal/embedded/assets/        embedded first-launch assets:
  config.yaml                    built-in default config
  default.sh                     default-profile provision script template
  provision.sh                   base image provision script (build VM, as root)
Taskfile.yaml                    build/test/install tasks
```