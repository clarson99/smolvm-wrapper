# AGENTS.md

Guidance for AI agents working in this repository. Reference for the project's
architecture, contracts, and conventions. (This file supersedes `PLAN.md` and
`SVM_PLAN.md`, which are rewrite-planning documents and may be deleted.)

## What this is

A single Go binary, `svm`, that runs AI coding agents (`pi`, `opencode`/`oc`,
`omp`, `maki`) inside per-directory [smolvm](https://github.com/smol-machines/smolvm)
microVMs. It is a thin orchestration layer: it shells out to the external
`smolvm` CLI for every real operation (`machine create/start/stop/exec/ls/update`,
`pack create`) and never re-implements VM mechanics itself.

One config file drives everything: `~/.config/svm/config.yaml` (a top-level
`svm:` block). Bootstrapped on first launch.

## Non-negotiable conventions

- Go module path, package imports, binary, and every **product** string is `svm`
  (module `svm`, packages `svm/internal/...`).
- Config keys are `SVM_*` (never `SMOLVM_*`).
- The name `smolvm-wrapper` is deprecated and must not be introduced. The
  lowercase `smolvm` appears only where it means the **external** dependency:
  the package `internal/smolvm` (the CLI runner) and messages/errors about the
  external binary ("smolvm is not installed or not on PATH"). Do not rename those.
- Hand-rolled argument parsing (stdlib string slicing + `exec.LookPath`); **no
  cobra/urfave/cli framework**. The only third-party dependency is
  `gopkg.in/yaml.v3`.
- Go 1.23 (`go.mod`). Commands exit with `os.Exit(cli.Run(...))`; `Run` returns
  0 = success, 1 = user/operation error, 2 = usage error.

## Build, test, run

```
task build      # go build -o ./svm .
task test       # go vet ./... && go test ./...
task install    # copies ./svm to ~/.local/bin/svm
task run -- <args>   # go run . <args>
```

Equivalent bare commands: `go build ./...`, `go vet ./...`, `go test ./...`.
The checked-in `./svm` binary is a build artifact (gitignored `/svm`).

## Package layout

```
main.go                          entry point; only os.Exit(cli.Run(...))
internal/cli/                    dispatch (cli.go), commands (commands.go),
                                 help text (help.go), shell-source, completion,
                                 logging (log.go)
internal/config/                 config.yaml types, Load, Defaults, Effective,
                                 override/validation/expansion (config.go),
                                 first-launch bootstrap (bootstrap.go)
internal/machine/                smolvm machine ops (machine.go), naming (name.go),
                                 mount specs (mounts.go), env/ssh flags (env.go)
internal/smolvm/                 CommandRunner interface + CLI implementation
internal/buildimg/               `svm build` orchestration (build.go)
internal/embedded/               go:embed assets (embed.go)
internal/embedded/assets/        config.yaml, provision/*.sh
```

`go:embed` requires assets to live under the embedding package's directory —
that is why `config.yaml` and the `provision/*.sh` scripts are in
`internal/embedded/assets/`, not a top-level `config/`.

## Command surface & dispatch

Reserved first-arg words (matched before profile lookup):
`build`, `images`, `disks`, `ls`, `status`, `sh` (and `shell`), `exec`,
`stop`, `rm` (and `remove`, `delete`), `clean`, `reset`, `config`, `profile`,
`help`, `auto-complete`, `shell-source`, `-h`, `--help`,
`--version`. **Any other first arg is treated as a profile name**
(`svm <profile> [args…]` → `cmdProfileLaunch`); unknown → error listing profiles.

Entry point `Run(ctx, args, in, out, errOut, environ, getwd)`:
- `home` from `$HOME` (fallback `os.UserHomeDir()`); `cwd` from `getwd` (fallback `os.Getwd()`).
- Config-load gate: the no-config commands (`help`, `--help`, `-h`, `--version`,
  `version`, `config defaults`, `config help`) return before
  touching config. Every other command runs `loadConfig`, which bootstraps when
  the config file is missing (see "Bootstrap"), then loads it.
- `loadConfig` requires `Which("smolvm")` before bootstrapping.

### Launch semantics (important)

- `svm` and `svm sh` (no args) → `launchDefaultExe`: run the default profile's
  `SVM_DEFAULT_EXE` in its VM. `bash` is special-cased to `bash -l`; any other
  exe runs as-is.
- `svm sh -p <profile>` / `svm sh --profile <profile>` → open a `bash -l` shell
  in that profile's VM (`launchShell`). No flag → default profile. `svm sh help`
  prints shell help; any other arg → usage error (2).
- `svm exec [-p <profile>|--profile <profile>] <cmd…>` → run `<cmd…>` in the
  default VM (or the named profile's VM with `-p`/`--profile`); strips a
  leading `--`; requires ≥1 arg.
- `svm <profile> [args…]` → run that profile's `SVM_DEFAULT_EXE` in its VM.
- **Stop-on-exit is only for `svm <profile>`**: after Exec returns it calls
  `StopForce`. `svm`, `svm sh` (with or without `-p`), and `svm exec` all leave
  the VM running (`stopOnExit=false` through `launchDefault`/`launchShell`).

The other lifecycle commands (`stop`, `rm`, `clean`, `reset`) operate on the
default-profile VM for `$PWD` when given no name, and take a name or `--all`
otherwise. `clean` skips running VMs; `rm` stops-then-deletes; `reset` = stop +
delete the cwd default VM so the next launch recreates it.

## Config resolution (`internal/config`)

`config.SVM` is the raw `svm:` block (file values, unexpanded). `Effective` is
the resolved per-profile view. Resolution order for scalars (per key):

1. **env var** (non-empty) — only the keys in `envScalars`, and only scalars;
2. **profile override** (`PROFILES` entry) when a matching entry exists —
   `default` included when it has an explicit entry;
3. **`svm:` block value**;
4. **built-in default** (from embedded `config.yaml`, via `applyBuiltins`).

`envScalars` (the scalar keys, listed in `config.go`): `SVM_DEFAULT_EXE`,
`SVM_IMAGE_NAME_PREFIX`, `SVM_MOUNT_CWD`, `SVM_LOG_DIR`, `SVM_IMAGE_DIR`,
`SVM_MACHINE_PREFIX`,
`SVM_CPUS`, `SVM_MEMORY`, `SVM_NET_FLAGS`, `SVM_SSH_AGENT`, `SVM_EXTRA_FLAGS`,
`SVM_GUEST_USER`, `SVM_GUEST_HOME`, `SVM_BASE_IMAGE`. Env key == YAML field name.
Resolution sequence: `Load` applies builtins to empty file values
(`applyBuiltins`); `Effective` does `v := *s` → `applyOverrides` (the matching
`PROFILES` entry, if any) → `applyEnv` last. `default` resolves with no
`PROFILES` entry; an explicit `- default:` entry overrides it like any other.
Because env is applied **last**, a non-empty env var wins over both the `svm:`
block and any profile override. Lists are **not** env-overridable.

Profile override is **strict replacement, never merge**: a field a profile sets
replaces the top-level value. Non-empty scalars replace; a **present list**
(even an empty one) replaces the whole list. An omitted field inherits the
`svm:` block value. `SVM_PROVISION_SCRIPTS` and `MOUNTS` therefore list their
complete contents per profile (the shared `default.sh` / shared mounts are
repeated explicitly).

Path expansion (`expandPath`, applied in `Effective`): leading `~`/`~/` → home;
`$HOME` → home; `$USER` and any other var → `os.Getenv`. Applied to
`ProvisionScripts`, `LogDir`, `Mount.Host`, `Mount.Guest` (via machine helpers),
`GuestUser`, `GuestHome`.

`GuestUser` defaults to `dev` when empty; `GuestHome` defaults to `/home/<GuestUser>`
when empty or `/home`.

Validation: YAML must parse; `SVM_PROFILE_NAME` (block and per-profile) must equal
`default` / its key; `SVM_SSH_AGENT ∈ {auto,on,off}` (case-insensitive);
`SVM_CPUS`/`SVM_MEMORY` parse as `int > 0`; `SVM_MOUNT_CWD` is a bool
(`true/1/yes/false/0/no`, case-insensitive); each `Mount.Mode ∈ {rw,ro}`, both
host and guest non-empty. Unknown keys are tolerated and skipped.

`svm config` / `svm config <profile>` print the **effective** config as YAML
(a marshaled `printableConfig`, wrapped under `svm:`); `svm config defaults`
prints the embedded `config.yaml` verbatim (with comments, no env/file applied).

## First-launch bootstrap (`internal/config/bootstrap.go`)

When `~/.config/svm/config.yaml` is absent, `loadConfig`:
1. requires the `smolvm` binary (else error + exit 1);
2. `Bootstrap` creates `~/.config/svm`, `~/.config/svm/provision`,
   image dir (`SVM_IMAGE_DIR`, default `~/.local/share/svm/images`), and log dir
   (`$HOME/.local/logs/svm`), then writes embedded `config.yaml` and every
   `provision/*.sh` (0644) if missing — idempotent;
3. prints the quickstart text **to stderr** (so script-emitting commands stay
   stdout-clean), then loads the fresh config.

The no-config commands listed above must never trigger bootstrap.

## Machines: naming, labels, lifecycle

`internal/machine` is the only place that talks to smolvm machine subcommands.

- `MachineName(prefix, profile, cwd)` =
  `prefix + "-" + profile + "-" + sanitize(base(cwd)) + "-" + sha256(resolvedCwd)[:8]`.
  `sanitize`: lowercase, keep `[a-z0-9-]`, truncate 20, fallback `root`.
  `resolvedCwd` = `filepath.Abs` + `EvalSymlinks`.
- Images: `ImageName(prefix, profile) = prefix + "-" + profile`;
  `ImagePath(dir, name) = dir/name + ".smolmachine"`. Image dir default
  `~/.local/share/svm/images` (config key `SVM_IMAGE_DIR`).
- Machine labels (constants in `machine.go`): `svm.managed=1` marks a VM as
  svm-owned; `svm.cwd`, `svm.profile`, `svm.image`, `svm.mounts`,
  `svm.mounts_hash` are recorded for listing/reconciliation.
- `Machine` JSON from `smolvm machine ls --json`: `name`, `state`, `labels`.

`Ensure(eff, cwd, hostHome, imageDir, allowHomeMount, environ, warn)` is the
single create-or-start path:
- Refuses to mount a cwd that is `$HOME` or an ancestor (unless
  `SVM_ALLOW_HOME_MOUNT=1`).
- Builds mount specs, fingerprints them (`MountsHash` = first 16 hex of sha256
  over sorted specs joined by `\n`), stores both in labels.
- Missing VM: requires the profile image exists (else `run 'svm build' first`);
  creates via `machine create --name … --from <image> --user <GuestUser>
  --cpus … --mem … --label … <netFlags> <sshArgs> <extraFlags> [cwd mount] -v <spec>…
  -- sleep infinity`.
- Existing stopped VM with a changed mount hash: reconciles via
  `machine update --remove-volume`/`-v` then updates the two labels.
- Existing running VM with a changed hash: warns to `svm stop` and relaunch.
- Starts if not running; on first creation copies `~/.gitconfig` into the guest
  home (best-effort) and `chown`s it.

If you change `smolvm machine …` flag names, verify them against
`smolvm machine create/exec/update --help` and `pack create --help` — the plan
flagged these as version-sensitive.

## Mounts (`internal/machine/mounts.go`)

`BuildMountSpecs(mounts, cwd, mountCwd, hostHome, guestHome, warn)` returns
`host:guest[:ro]` specs:
- Prepend `cwd:cwd` when `mountCwd`.
- Skip a mount whose host == cwd.
- `ro` mount: skipped silently when host dir is absent.
- `rw` mount: `MkdirAll(host, 0755)`; failure → warn + skip (never fatal).
- Host expansion (`expandHost`): `~`/`~/x` → host home; absolute stays; else join
  host home. Guest expansion (`GuestPath`): `~`/`~/x` → guest home; absolute
  stays; else join guest home.

## Exec, env, secrets (`internal/machine/env.go`, `machine.Exec`)

`machine.Exec` runs `machine exec --name <n> [--workdir <cwd>] --user <user> -i
[-t] <envArgs> <secretArgs> <cmd…>` via `RunPassthrough` (inherited stdio).
`-i` always; `-t` iff tty (caller detects stdin and stdout are char devices).
No `--` separator is passed.

- `GitEnvArgs(environ, name, email)`: `-e TERM=<TERM|xterm-256color>`, `-e
  COLORTERM` when set, and `-e GIT_AUTHOR/COMMITTER_NAME/EMAIL` pairs from the
  host git identity. Identity resolution: `GIT_AUTHOR_NAME`/`GIT_AUTHOR_EMAIL`
  env first, then `git config --global user.name/user.email` (run directly via
  `exec.CommandContext`, in `cli`).
- `SecretEnvArgs(forward, environ)`: for each `FORWARD_ENV_VARS` name matching
  `^[A-Za-z_][A-Za-z0-9_]*$` that is set (non-empty), emit
  `--secret-env NAME=NAME` (value resolved by smolvm from the host; never
  persisted).
- `SSHAgentFlag(agent, sock)`: `on` → `--ssh-agent`; `auto` (or
  `1/true/yes`) → `--ssh-agent` iff `SSH_AUTH_SOCK` set; `off`/`0/false/no` →
  none; else error.

## Build orchestration (`internal/buildimg`)

`svm build [-p <profile>]`; no arg builds only the **default** profile's image.
A single profile is selected positionally (`svm build <profile>`) or via
`-p`/`--profile`. Publishing: `<prefix>-<profile>.smolmachine` in the image
dir. Version/env knobs passed into the build VM: `PI_VERSION`,
`OPENCODE_VERSION`, `OMP_VERSION`, `MAKI_VERSION`, `GH_VERSION`, `NTN_VERSION`,
`SMOLVM_VERSION` (only those set in the host env), plus `SVM_GUEST_USER` and
`SVM_GUEST_HOME`.

Process: create a temp build VM from `SVM_BASE_IMAGE`, `machine cp` the
concatenated `SVM_PROVISION_SCRIPTS` (in list order) as a single script, run it
— passing `SVM_GUEST_USER`, `SVM_GUEST_HOME`, and the build version vars — then
`machine stop`, `pack create --from-vm … --no-sign --cpus … --mem … -o
<tmp>/out`, then atomically publish the `.smolmachine` sidecar (tmp file +
`os.Rename`). Cleanup of the build VM/tmpdir unless `SVM_BUILD_KEEP=1`.

## Embedded assets (`internal/embedded`)

`embed.go` exposes `ConfigYAML()` and `ProvisionScripts()` (a `[]ProvisionScript`
of `{Name, Data}`, one per `assets/provision/*.sh`, sorted by name) via
`//go:embed assets/config.yaml assets/provision/*.sh`. The embedded `config.yaml`
is written **verbatim** on first launch (comments preserve), and every embedded
provision script is written under `~/.config/svm/provision/`. `svm config
defaults` returns the config verbatim bytes; `svm config`/`svm config <profile>`
are program-marshaled (no comments). `svm reset config` and `svm reset scripts`
restore the embedded `config.yaml` and `provision/*.sh` respectively, backing up
the previous file as `<file>.<timestamp>.bak`.

## shell-source & completion (`internal/cli`)

- `svm shell-source bash|zsh|fish` prints launcher functions for every named
  profile except `default` (`pi() { svm pi "$@"; }` / fish `function pi; svm pi
  $argv; end`) plus static aliases: `svmbuild`, `svmclean`, `svmimages`,
  `svmls`, `svmstatus`, `svmsh` (→ `svm sh`), `svmstop`, `svmrm`,
  `svmreset`, `svmdisks`. `svm` is invoked bare (assumed on PATH).
- `svm auto-complete bash|zsh|fish` completes top-level reserved words + named
  profiles.

## Logging

`internal/cli/log.go`: `logger.Logf` mirrors messages to stderr and appends
timestamped lines to `<SVM_LOG_DIR>/svm.log` (dir created lazily, file opened
on first write). Build/ensure steps log through this. Not a full log lib —
append-only, mutex-guarded.

## Testing conventions

Each package has `*_test.go`; the standard fixture is a fake
`smolvm.CommandRunner` that records every invocation and returns scripted JSON/
stdout (see `internal/testutil/testutil.go`, `internal/cli/cli_test.go`).
Use `t.Setenv` and temp `$HOME`. Existing matrix covers: config defaults/
env-override/strict-profile-override/validation; machine naming/mount/env-flag helpers and
`Ensure` (create, home-mount refusal, reconcile, missing image); CLI dispatch
(happy path + bounds: 0-arg exec, `sh <other>`, unknown command/profile, empty
`--all`, missing machines); bootstrap idempotency and no-config commands;
buildimg arg sequences and same-script reuse.

When changing behavior, the cheapest check is `go test ./...` on the touched
packages (run `go vet ./...` too). Real-VM smoke (create/build/exec) is
slow and manual; static/fake-runner tests are the fast path.

## Adding a new agent harness

A "harness" = a named profile (`svm <name>` launches it) + its agent binary
installed in the guest image + its config/state mounts. Adding one touches the
two embedded assets and (optionally) one Go slice; launchers/completion follow
automatically (see step 2).

### 1. Install the binary in the guest image

Add a new `internal/embedded/assets/provision/<name>.sh` that puts the agent on
the guest PATH (existing blocks install to `/usr/local/bin`; e.g. `opencode` is
also symlinked to `/usr/local/bin/oc`). Follow the `omp`/`maki` pattern: resolve
a version, download the release, verify the checksum, install. `default.sh`
installs the shared toolchain (git, curl, node/npm via mise, gh, smolvm, …) and
runs first, so an agent script only needs its own install steps. `go:embed
assets/provision/*.sh` in `embed.go` picks the new script up automatically, and
`svm reset scripts`/bootstrap will write it.

Version-pinning convention: the block reads `${NAME_VERSION:-latest}` (e.g.
`${MAKI_VERSION:-latest}`) so hosts can pin at build time. To make `svm build`
forward that var into the build VM, add it to `buildVersionVars` in
`internal/buildimg/build.go`.

### 2. Add a profile to the embedded config

In `internal/embedded/assets/config.yaml` add an entry under `PROFILES:`:

```yaml
    - <name>:
        SVM_PROFILE_NAME: <name>
        SVM_DEFAULT_EXE: <name>          # binary run in the guest by `svm <name>`
        SVM_PROVISION_SCRIPTS:           # complete list — strict replacement, no merge
            - "$HOME/.config/svm/provision/default.sh"
            - "$HOME/.config/svm/provision/<name>.sh"
        MOUNTS:                          # complete list — shared mounts plus this agent's
            - [~/.agents, .agents, rw]
            - [~/.config/git, .config/git, rw]
            - [~/.config/gh, .config/gh, rw]
            - [~/.<name>, .<name>, rw]   # agent config/state, created on demand
        # FORWARD_ENV_VARS: [...]        # optional; a set list REPLACES the top-level list
```

- The profile name becomes the shell launcher (`<name>() { svm <name> "$@"; }`)
  and appears in `svm profile` output and completion.
- `SVM_DEFAULT_EXE` may differ from the profile name (`oc` → `opencode`).
- Profile fields **strictly replace** the top-level values (no merging): a
  profile's `SVM_PROVISION_SCRIPTS` and `MOUNTS` must list their complete
  contents, shared entries included.
- `MOUNTS` entries are `[host, guest, rw|ro]`; guest paths are relative to the
  guest home unless absolute. Missing rw host dirs are auto-created.
- Agents with multiple state dirs list several entries
  (`~/.config/<name>`, `~/.local/share/<name>`, `~/.cache/<name>`, …) like the
  `oc`/`maki` profiles.
- Secrets this agent alone needs go in the profile's `FORWARD_ENV_VARS`
  (forwarded per-launch via `--secret-env`, only when set on the host); note
  that a profile `FORWARD_ENV_VARS` replaces the top-level list, so repeat keys
  shared across agents if you set it.

No code change is needed for launchers or completion: `svm shell-source` and
`svm auto-complete` iterate `cfg.Profiles()`, so a new named profile is emitted
automatically.

### 3. Keep installed configs in sync

Bootstrap only writes `config.yaml` when the file is absent, so existing
installs won't see a new profile from a rebuilt binary. Users must add the new
`PROFILES:` entry to `~/.config/svm/config.yaml` manually (copy it from
`internal/embedded/assets/config.yaml`).

### 4. Test

- `internal/config/config_test.go` → `TestDefaults` hard-codes the profile
  list, base mount count, and forwarded-env count (`5` profiles,
  `omp|pi|oc|maki` order, `3` mounts, `19` env vars). Update these when the
  embedded asset changes.
- `internal/buildimg/build_test.go` → `TestBuildNoArgBuildsDefaultOnly` builds
  with no argument and asserts exactly one build VM and only the
  `svm-default.smolmachine` image. `writeProvisionScripts` seeds all five
  script files so a stray all-profiles build would be caught.
- `internal/cli/cli_test.go` exercises profiles generically via `omp`
  (`TestProfileLaunchStopsOnExit`, `TestBareSvmHonorsDefaultExe`) — no golden
  `shell-source`/`auto-complete` assertion exists today, so a new profile needs
  no update there. Add a parallel `TestProfileLaunchStopsOnExit`-style case
  for the new profile if you want explicit coverage.
- Run `task test` (`go vet ./...` + `go test ./...`).

`provision/*.sh` have no host-side unit test (they run only inside the build
VM). Syntax-check with `bash -n`, then verify end-to-end with a one-off
`svm build <name>` (real smolvm VM, minute-scale).

## Footguns / gotchas

- **env-vs-profile precedence**: env is applied last in `Effective` (after
  `applyOverrides`), so a non-empty env var wins over a profile override.
  If you reorder `Effective`, keep env last or precedence breaks.
- **Stdout purity**: bootstrap quickstart and all logging go to stderr so
  `svm shell-source`/`svm auto-complete`/`svm config` stay pipe-safe. Keep
  new script/print commands stdout-clean.
- **Exit codes**: distinguish 1 (operation/user error) from 2 (usage). `svm
  <profile>` propagates the guest command's exit code.
- **`svm` vs `svm sh`**: both run `SVM_DEFAULT_EXE` (aliases); `svm sh -p
  <profile>` runs a named profile's exe. There is no `svm sh bash` (removed);
  the `svmsh` alias maps to `svm sh`.
- **Machine names embed `$PWD`**: symlink resolution (`EvalSymlinks`) means two
  paths to the same dir map to one VM; small cwd changes change the hash.
- **Only `svm <profile>` stops the VM on exit**; `exec`/`sh` leave it running —
  users must `svm stop` to apply mount changes to a running VM.
- **Never** introduce `smolvm-wrapper`/`SMOLVM_*` in product-facing code, help,
  labels, or doc strings.