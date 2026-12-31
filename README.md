# smolvm-wrapper

Run AI coding agents (`pi`, `opencode`, `omp`, `maki`) safely inside a [smolvm](https://github.com/smol-machines/smolvm) microVM, with only your current directory and a short whitelist of agent config directories mounted from the host.

Each working directory gets its own persistent smolvm VM. Typing `pi`, `oc`, `omp`, or `maki` in a terminal creates (or starts) that VM and runs the harness inside it.

## Requirements

- `smolvm` on `PATH` (`brew install smol-machines/tap/smolvm`)
- `python3` (used to read `smolvm machine ls --json`)
- `git`
- `zsh` or `bash`

## Setup

1. Source `profile.sh` from your shell rc:

   ```sh
   # ~/.zshrc (or ~/.bash_profile for bash)
   source ~/projects/smolvm-wrapper/profile.sh
   ```

2. Build the VM image (publishes to `~/.smolvms/dev.smolmachine`):

   ```sh
   svm build
   ```

   This creates a temporary smolvm VM from `debian:12`, installs common developer tooling and Go, Rust, Python, and Node.js via [mise](https://mise.jdx.dev), then the agent harnesses (pi, opencode, omp, maki), packs it, and removes the build VM.

3. Open a new shell (or re-source the rc) and run an agent from any project directory:

   ```sh
   cd ~/projects/my-app
   pi            # pi inside the VM for this directory
   oc            # opencode inside the VM for this directory
   omp           # omp inside the VM for this directory
   maki          # maki inside the VM for this directory
   ```

## Commands

Added by `profile.sh`:

| Command | Description |
|---|---|
| `pi [args...]` | Run `pi` in the VM for `$PWD`; the VM stops when `pi` exits |
| `oc [args...]` | Run `opencode` in the VM for `$PWD`; the VM stops when `opencode` exits |
| `omp [args...]` | Run `omp` in the VM for `$PWD`; the VM stops when `omp` exits |
| `maki [args...]` | Run `maki` in the VM for `$PWD`; the VM stops when `maki` exits |
| `svm build [name]` | Build the image and publish it to `~/.smolvms/<name>.smolmachine` |
| `svm images` | List published images |
| `svm disks [--all]` | Show each VM's on-disk usage plus the shared image size |
| `svm ls [--all]` | List VMs (managed by `svm` by default) |
| `svm status` | Show the current directory's VM status |
| `svm shell [name]` | Open a shell in the current directory's VM (or a named VM) |
| `svm exec <cmd...>` | Run a command in the current directory's VM |
| `svm stop [name\|--all]` | Stop this directory's VM, a named VM, or all managed VMs |
| `svm rm [name\|--all]` | Delete this directory's VM, a named VM, or all managed VMs |
| `svm clean` | Delete non-running managed VMs (running ones are skipped) |
| `svm reset` | Delete this directory's VM so it is recreated on next use |
| `svm help` | Show usage |

Aliases: `svmbuild`, `svmclean`, `svmdisks`, `svmimages`, `svmls`, `svmstatus`, `svmsh`, `svmstop`, `svmrm`, `svmreset`.

The host's native `pi`/`omp`/`opencode`/`maki` binaries remain available via `command pi`, `command omp`, `command opencode`, `command maki` if you need to bypass the VM.

## What is mounted

On first launch in a directory, the VM is created with:

- **Current working directory** — read-write, mounted at the same absolute path inside the VM, so paths and git operations match the host.
- **Agent config/state directories** from `config/mounts.conf` (missing `rw` directories are created on the host so they always mount; each entry cites the docs where the path was found):
  - `pi` — `~/.pi`
  - `opencode` — `~/.config/opencode`, `~/.local/share/opencode`, `~/.local/state/opencode`, `~/.cache/opencode`
  - `omp` — `~/.omp`
  - `maki` — `~/.config/maki`, `~/.local/share/maki`, `~/.local/state/maki`, `~/.cache/maki`, `~/.local/logs/maki`
  - shared provider config the agents import — `~/.claude`, `~/.config/claude`
  - `~/.config/git`, `~/.config/gh` (GitHub CLI credentials; `GH_TOKEN`/`GITHUB_TOKEN` from `config/env.list` are also forwarded)
  - shared Agent Skills — `~/.agents` (all four agents discover `~/.agents/skills/<name>/SKILL.md`; e.g. the host-side `linear` and `notion-cli` skills)
- **Git identity** — `~/.gitconfig` is copied into the VM, and `user.name`/`user.email` are also passed as environment variables.
- **SSH agent** — forwarded with `--ssh-agent` when `SSH_AUTH_SOCK` is set; private keys are never copied into the VM.
- **Secrets** — host environment variables listed in `config/env.list` (API keys, tokens) are forwarded per launch with `smolvm --secret-env`, so values are never persisted in the machine record.
- **Network** — enabled with `--net` by default. Restrict it via `SMOLVM_NET_FLAGS` if desired.

The guest runs as user `dev` (uid/gid 1000, home `/home/dev`) with passwordless `sudo`, Node.js, Python 3, Go, and Rust (installed via [`mise`](https://mise.jdx.dev)), build tools, git/gh, the Notion CLI (`ntn`), ripgrep, fd, bat, jq, tmux, etc.

GitHub CLI (`gh`, installed from the official release with a pinned version override) uses the forwarded `GH_TOKEN`/`GITHUB_TOKEN` or the mounted `~/.config/gh`. Git over HTTPS in the guest is configured to use `gh auth git-credential`.

Linear access uses the host-side skill at `~/.agents/skills/linear/SKILL.md` (mounted at `/home/dev/.agents/skills/linear/SKILL.md`) and the forwarded `LINEAR_API_KEY` secret; the skill talks to Linear's GraphQL API directly, so no per-agent MCP configuration or OAuth login inside the VM is required.

Notion access uses the Notion CLI (`ntn`, installed from the official release with a pinned version override) with the forwarded `NOTION_API_TOKEN` personal access token, plus the host-side skill at `~/.agents/skills/notion-cli/SKILL.md` (mounted at `/home/dev/.agents/skills/notion-cli/SKILL.md`). The CLI talks to Notion's REST API directly, so no per-agent MCP configuration or OAuth login inside the VM is required.

### Safety notes

- Only `$PWD` and the explicit entries in `config/mounts.conf` are visible to the agent. Everything else in your home directory (including `~/.ssh`, keychains, other projects) is outside the VM.
- Launching an agent from `$HOME` (or an ancestor of it, like `/`) is refused because it would mount your whole home directory. Override with `SMOLVM_ALLOW_HOME_MOUNT=1` if you really want that.
- Config directories are mounted read-write because the agents store credentials and sessions there. Change the mode column in `config/mounts.conf` to `ro` if you want read-only mounts.
- Adding, removing, or changing an entry in `config/mounts.conf` applies to an existing stopped VM on its next launch (`svm shell`, `svm exec`, or an agent launcher); a running VM picks it up after `svm stop` and the next launch.
- The agents still have full network access by default and can modify the mounted directories and your current project — the VM boundary protects the rest of the host.

## Configuration

- `config/smolvm.conf` — image name/dir, CPUs/memory, network flags, SSH agent mode, extra `machine create` flags, guest user/home, build base image.
- `config/mounts.conf` — host directory whitelist (`HOST | GUEST | rw|ro`). Guest paths are relative to the guest home unless absolute.
- `config/env.list` — host environment variable names forwarded as secrets.

Environment variables from `config/smolvm.conf` can be overridden in your shell (as plain assignments before sourcing `profile.sh`) or on the command line for build/pin overrides:

```sh
SMOLVM_MEMORY=4096 pi
OMP_VERSION=19.8.14 PI_VERSION=1.11.0 GH_VERSION=2.108.0 NTN_VERSION=0.23.38 svm build
SMOLVM_NET_FLAGS="--net --block-private" pi
```

## Lifecycle

- VMs are persistent per working directory and named `svm-<dir>-<hash>`. They stop automatically when the launched agent (`pi`, `oc`, `omp`, `maki`) exits, and are started on demand next time; they keep installed packages/tool state in their own overlay, while agent config/sessions live in the mounted host directories. `svm shell` / `svm exec` leave the VM running until you run `svm stop`.
- Changing `config/mounts.conf` is picked up automatically on the next launch of a stopped VM: its mounts are reconciled with `smolvm machine update` before it starts. A VM that is still running keeps its mounts until it stops (`svm stop`) and is relaunched.
- After rebuilding the image (`svm build`), existing VMs keep their old image. Run `svm reset` in that directory (or `svm rm --all`) so the next launch recreates it.
- `svm ls` shows each managed VM and its working directory. `svm ls --all` also shows other smolvm machines.
- Images are published as `~/.smolvms/<name>.smolmachine`. Only the `.smolmachine` sidecar is kept (the pack stub binary is discarded).

## Layout

```
profile.sh              functions/aliases to source from zsh or bash
bin/smolvm-agent        runs pi/oc/omp/maki inside the directory's VM
bin/svm                 VM and image management
lib/common.sh           shared bash helpers
build/build-image.sh    builds and publishes the image via a temporary smolvm VM
build/provision.sh      runs inside the build VM (apt packages, mise toolchains, gh, ntn, pi, opencode, omp, maki)
config/smolvm.conf      defaults
config/mounts.conf      host directories mounted into every agent VM
config/env.list         env vars forwarded as secrets
skills/add-agent-harness.md   checklist for adding a new agent harness
```


