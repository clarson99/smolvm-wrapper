# smolvm-wrapper

Run AI coding agents (`pi`, `opencode`, `omp`) safely inside a [smolvm](https://github.com/smol-machines/smolvm) microVM, with only your current directory and a short whitelist of agent config directories mounted from the host.

A single persistent smolvm VM (`svm`) is shared by every directory. Typing `pi`, `oc`, or `omp` in a terminal creates (or starts) that one VM and runs the harness inside it, with your current directory mounted for the duration of the run.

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

   This creates a temporary smolvm VM from `debian:12`, installs common developer tooling and Go, Rust, Python, and Node.js via [mise](https://mise.jdx.dev), then the three agent harnesses, packs it, and removes the build VM.

3. Open a new shell (or re-source the rc) and run an agent from any project directory:

   ```sh
   cd ~/projects/my-app
   pi            # pi inside the shared VM for this directory
   oc            # opencode inside the shared VM for this directory
   omp           # omp inside the shared VM for this directory
   ```

## Commands

Added by `profile.sh`:

| Command | Description |
|---|---|
| `pi [args...]` | Run `pi` in the shared VM for `$PWD` |
| `oc [args...]` | Run `opencode` in the shared VM for `$PWD` |
| `omp [args...]` | Run `omp` in the shared VM for `$PWD` |
| `svm build [name]` | Build the image and publish it to `~/.smolvms/<name>.smolmachine` |
| `svm images` | List published images |
| `svm disks [--all]` | Show each VM's on-disk usage plus the shared image size |
| `svm ls [--all]` | List VMs (managed by `svm` by default) |
| `svm status [name]` | Show the shared VM's status (or a named VM) |
| `svm shell [name]` | Open a shell in the shared VM (or a named VM) |
| `svm exec <cmd...>` | Run a command in the shared VM |
| `svm stop [name\|--all]` | Stop the shared VM, a named VM, or all managed VMs |
| `svm rm [name\|--all]` | Delete the shared VM, a named VM, or all managed VMs |
| `svm clean` | Delete non-running managed VMs (running ones are skipped) |
| `svm reset` | Delete the shared VM so it is recreated on next use |
| `svm help` | Show usage |

Aliases: `svmbuild`, `svmclean`, `svmdisks`, `svmimages`, `svmls`, `svmstatus`, `svmsh`, `svmstop`, `svmrm`, `svmreset`.

The host's native `pi`/`omp`/`opencode` binaries remain available via `command pi`, `command omp`, `command opencode` if you need to bypass the VM.

## What is mounted

The VM is created on first launch with:

- **Current working directory** — read-write, mounted at the same absolute path inside the VM for the duration of each run, so paths and git operations match the host.
- **Agent config/state directories** from `config/mounts.conf` (only those that exist on the host):
  - `~/.claude`, `~/.config/claude`
  - `~/.pi`
  - `~/.omp`, `~/.config/omp`
  - `~/.config/opencode`, `~/.local/share/opencode`, `~/.local/state/opencode`, `~/.cache/opencode`
  - `~/.config/git`, `~/.config/gh`
- **Git identity** — `~/.gitconfig` is copied into the VM, and `user.name`/`user.email` are also passed as environment variables.
- **SSH agent** — forwarded with `--ssh-agent` when `SSH_AUTH_SOCK` is set; private keys are never copied into the VM.
- **Secrets** — host environment variables listed in `config/env.list` (API keys, tokens) are forwarded per launch with `smolvm --secret-env`, so values are never persisted in the machine record.
- **Network** — enabled with `--net` by default. Restrict it via `SMOLVM_NET_FLAGS` if desired.

The guest runs as user `dev` (uid/gid 1000, home `/home/dev`) with passwordless `sudo`, Node.js, Python 3, Go, and Rust (installed via [`mise`](https://mise.jdx.dev)), build tools, git/gh, ripgrep, fd, bat, jq, tmux, etc.

### Safety notes

- Only the `$PWD` of the current run and the explicit entries in `config/mounts.conf` are visible to the agent (the directory is unmounted again when the run ends). Everything else in your home directory (including `~/.ssh`, keychains, other projects) is outside the VM.
- Launching an agent from `$HOME` (or an ancestor of it, like `/`) is refused because it would mount your whole home directory. Override with `SMOLVM_ALLOW_HOME_MOUNT=1` if you really want that.
- Config directories are mounted read-write because the agents store credentials and sessions there. Change the mode column in `config/mounts.conf` to `ro` if you want read-only mounts.
- The agents still have full network access by default and can modify the mounted directories and your current project — the VM boundary protects the rest of the host.

## Configuration

- `config/smolvm.conf` — shared VM name, image name/dir, CPUs/memory, network flags, SSH agent mode, extra `machine create` flags, guest user/home, build base image.
- `config/mounts.conf` — host directory whitelist (`HOST | GUEST | rw|ro`). Guest paths are relative to the guest home unless absolute.
- `config/env.list` — host environment variable names forwarded as secrets.

Environment variables from `config/smolvm.conf` can be overridden in your shell (as plain assignments before sourcing `profile.sh`) or on the command line for build/pin overrides:

```sh
SMOLVM_MEMORY=4096 pi
OMP_VERSION=19.8.14 PI_VERSION=1.11.0 svm build
SMOLVM_NET_FLAGS="--net --block-private" pi
```

## Lifecycle

- One shared VM named `svm` is reused across every directory. It is created on first launch and kept running; each launch mounts the current directory into it for the run and unmounts it again when the agent exits. Installed packages/tool state lives in the VM's own overlay, while agent config/sessions live in the mounted host directories.
- After rebuilding the image (`svm build`) or changing `config/mounts.conf`, the VM keeps its old image/mounts. Run `svm reset` (or delete the VM) so the next launch recreates it.
- `svm ls` shows the shared VM (plus any older per-directory VMs still present). `svm ls --all` also shows other smolvm machines.
- If you have per-directory VMs left over from an earlier version (named `svm-<dir>-<hash>`), remove them with `smolvm machine delete --name <name> -f`, or run `svm rm --all` and let the shared VM be recreated on the next launch.
- Images are published as `~/.smolvms/<name>.smolmachine`. Only the `.smolmachine` sidecar is kept (the pack stub binary is discarded).

## Layout

```
profile.sh              functions/aliases to source from zsh or bash
bin/smolvm-agent        runs pi/oc/omp inside the shared VM
bin/svm                 VM and image management
lib/common.sh           shared bash helpers
build/build-image.sh    builds and publishes the image via a temporary smolvm VM
build/provision.sh      runs inside the build VM (apt packages, mise toolchains, pi, opencode, omp)
config/smolvm.conf      defaults
config/mounts.conf      host directories mounted into every agent VM
config/env.list         env vars forwarded as secrets
```
