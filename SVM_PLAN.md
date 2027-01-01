# Go rewrite → single `svm` binary (repo renamed `svm`)

## Context

Rewrite the bash/`profile.sh` application (bin/svm, bin/smolvm-agent, lib/common.sh, profile.sh, config/*, build/*) into one Go executable named `svm` configured by a single YAML file at `~/.config/svm/config.yaml`. Every command in the PLAN.md `svm help` listing must exist; every `SVM_*` config key must be read from the file and overridable by an env var; smolvm must be present on the host; first launch bootstraps config/image/log dirs and prints quickstart. The binary keeps shelling out to the `smolvm` CLI (verified installed at `/usr/local/bin/smolvm`); it no longer requires `python3` (JSON is parsed in Go).

Naming rule (non-negotiable): `smolvm-wrapper` is deprecated and must not appear in the new implementation. The product/binary name is `svm`; the repository will be renamed `svm`. Use `svm` for the Go module path (`svm/...`), package imports, binary name, user-visible help/error/log strings, and machine/image labels/prefixes. Configuration keys use the `SVM_*` prefix (never `SMOLVM_*`). The legacy string may appear only inside the `DEPRECATED_FILE` comments of Phase 0 and in this plan's Context/reference notes.

Decisions locked in:
- **Per-profile images** — `svm build` publishes `<image-prefix>-<profile>.smolmachine` per profile; a VM is created `--from` its profile's image.
- **Merge + dedupe** — a profile's `MOUNTS`/`FORWARD_ENV_VARS` append to the defaults (deduped); `SVM_PROVISION_SCRIPTS` replaces the default list when a profile sets it, inherits it otherwise.
- **Full parity config** — shipped `config.yaml` defines `default`, `pi`, `oc` (opencode), `omp`, `maki` profiles.

## Repo scaffold (final layout)

```
go.mod                      module svm ; go 1.23 ; require gopkg.in/yaml.v3 v3.0.1
go.sum
main.go                     package main ; only: os.Exit(cli.Run(...))
Taskfile.yaml
.gitignore                  add "/svm" and "/dist/" (keep existing lines)
internal/config/            structs, Load, Defaults, Effective, expand, template asset
internal/smolvm/            CommandRunner interface + CLI impl
internal/machine/           machine ops + pure helpers (naming, mounts, env flags)
internal/buildimg/          svm build orchestration
internal/cli/               dispatch, help, shell-source, completion, quickstart
internal/embedded/          embedded assets (provision.sh, config.yaml, default.sh)
internal/embedded/assets/provision.sh
internal/embedded/assets/config.yaml
internal/embedded/assets/default.sh
```

`go:embed` requires assets to live in/under the package dir (hence `internal/embedded/assets/`). Hand-rolled arg parsing (stdlib `flag` for leaf flags, string slicing for subcommands); **no cobra/urfave**. Only third-party dep is `gopkg.in/yaml.v3`.

## Phase 0 — deprecate legacy + scaffold

1. For each legacy runtime file — `bin/svm`, `bin/smolvm-agent`, `lib/common.sh`, `profile.sh`, `build/build-image.sh`, `build/provision.sh`, `config/smolvm.conf`, `config/mounts.conf`, `config/env.list` — insert a comment as **line 2** (after the shebang where present, else line 1) with the literal:
   `# DEPRECATED_FILE: superseded by the Go rewrite (internal/). Kept only as rewrite reference; do not extend or execute.`
   (all are `#`-commentable; `config/env.list` already uses `#` comments). Do not touch `PLAN.md`, `README.md`, `skills/`.
2. `go mod init svm`; create `go.mod` with `go 1.23`; `go get gopkg.in/yaml.v3@v3.0.1`.
3. Create the empty package dirs above + `main.go` (the exact `main` below). `go build ./...` green before any command logic.
4. Create `TODO.md` at repo root: one checkbox per Phase/step below; keep it checked off as work lands (requested by PLAN.md).

`main.go`:
```go
package main

import (
	"context"
	"os"

	"svm/internal/cli"
)

func main() {
	os.Exit(cli.Run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Environ(), os.Getwd))
}
```

## Phase 1 — config package

### Types (`internal/config/config.go`)

```go
type SVM struct {
	ProfileName       string   `yaml:"SVM_PROFILE_NAME"`
	DefaultExe        string   `yaml:"SVM_DEFAULT_EXE"`
	ProvisionScripts  []string `yaml:"SVM_PROVISION_SCRIPTS"`
	ImageNamePrefix   string   `yaml:"SVM_IMAGE_NAME_PREFIX"`
	MountCwd          string   `yaml:"SVM_MOUNT_CWD"`
	LogDir            string   `yaml:"SVM_LOG_DIR"`
	MachinePrefix     string   `yaml:"SVM_MACHINE_PREFIX"`
	CPUs              string   `yaml:"SVM_CPUS"`
	Memory            string   `yaml:"SVM_MEMORY"`
	NetFlags          string   `yaml:"SVM_NET_FLAGS"`
	SSHAgent          string   `yaml:"SVM_SSH_AGENT"`
	ExtraFlags        string   `yaml:"SVM_EXTRA_FLAGS"`
	GuestUser         string   `yaml:"SVM_GUEST_USER"`
	GuestHome         string   `yaml:"SVM_GUEST_HOME"`
	BaseImage         string   `yaml:"SVM_BASE_IMAGE"`
	Mounts            []Mount  `yaml:"MOUNTS"`
	ForwardEnvVars    []string `yaml:"FORWARD_ENV_VARS"`
	Profiles          []Profile `yaml:"PROFILES"`
}

type Mount struct{ Host, Guest, Mode string } // YAML: [host, guest, rw|ro]; mode optional, default "rw"

type Profile struct {
	Name      string
	Overrides ProfileOverrides
}

type ProfileOverrides struct {
	ProfileName      string   `yaml:"SVM_PROFILE_NAME"`
	DefaultExe       string   `yaml:"SVM_DEFAULT_EXE"`
	ProvisionScripts []string `yaml:"SVM_PROVISION_SCRIPTS"`
	ImageNamePrefix  string   `yaml:"SVM_IMAGE_NAME_PREFIX"`
	MountCwd         string   `yaml:"SVM_MOUNT_CWD"`
	LogDir           string   `yaml:"SVM_LOG_DIR"`
	MachinePrefix    string   `yaml:"SVM_MACHINE_PREFIX"`
	CPUs             string   `yaml:"SVM_CPUS"`
	Memory           string   `yaml:"SVM_MEMORY"`
	NetFlags         string   `yaml:"SVM_NET_FLAGS"`
	SSHAgent         string   `yaml:"SVM_SSH_AGENT"`
	ExtraFlags       string   `yaml:"SVM_EXTRA_FLAGS"`
	GuestUser        string   `yaml:"SVM_GUEST_USER"`
	GuestHome        string   `yaml:"SVM_GUEST_HOME"`
	BaseImage        string   `yaml:"SVM_BASE_IMAGE"`
	Mounts           []Mount  `yaml:"MOUNTS"`
	ForwardEnvVars   []string `yaml:"FORWARD_ENV_VARS"`
}
```

Custom yaml unmarshalers (implement with `*yaml.Node`):
- `Mount.UnmarshalYAML`: sequence of 2–3 scalars → `[Host, Guest, (Mode|"rw")]`; error otherwise.
- `Profile.UnmarshalYAML`: a mapping with exactly one key == profile name; the value is the `ProfileOverrides` map. Error on 0 or >1 keys.

### `Effective` (resolved per-profile view)

```go
type Effective struct {
	Profile          string
	DefaultExe       string
	ProvisionScripts []string // expanded absolute paths
	ImageNamePrefix  string
	ImageName        string   // prefix + "-" + profile
	MachinePrefix    string
	MountCwd         bool
	LogDir           string   // expanded
	CPUs             string
	Memory           string
	NetFlags         string
	SSHAgent         string
	ExtraFlags       string
	GuestUser        string
	GuestHome        string
	BaseImage        string
	Mounts           []Mount  // merged/deduped/expanded
	ForwardEnvVars   []string // merged/deduped
}
```

### API

```go
func Defaults() SVM                     // built-in defaults ONLY (no file/env); == embedded config.yaml content
func Load(path string, environ []string) (*SVM, error)   // parse YAML + apply scalar env overrides + validate
func (s *SVM) Profiles() []string       // ["default", "omp", "pi", "oc", "maki", ...] — "default" first, then file order
func (s *SVM) HasProfile(name string) bool
func (s *SVM) Effective(profile string, home string) (*Effective, error)
func DefaultProfile() string            // "default"
```

- **Built-in defaults**: canonical values are exactly the embedded `config.yaml` content (see "Embedded assets"), with `GuestUser` default `dev` and `GuestHome` default `/home/dev` when `$USER` is empty.
- **Scalar env precedence** (per key, e.g. `SVM_CPUS`): `environ` value (non-empty) → profile override (named profiles only) → `svm:` block value → built-in. Env key == YAML field name.
- **Lists are NOT env-overridable** (`MOUNTS`, `FORWARD_ENV_VARS`, `PROVISION_SCRIPTS`, `PROFILES`). Only scalars are. Tests for "every env listed" therefore cover the scalar keys.
- **Profile merge** (named profile P, effective resolution): start from resolved `svm:` defaults (already env'd), then apply P's `ProfileOverrides` for scalars that are non-zero; `MOUNTS` = defaults ⊕ P's (dedupe by `host:guest`, P's entry wins a mode conflict, order = defaults then P-only entries); `FORWARD_ENV_VARS` = union preserving defaults-then-extras order; `PROVISION_SCRIPTS` = P's list if non-empty else default list. `default` profile = resolved `svm:` defaults, no override.
- **Path expansion** (applied inside `Effective` only, to: `ProvisionScripts`, `LogDir`, `Mount.Host`, and `Mount.Guest` when relative): leading `~`/`~/` → `home`; then `$USER`/`$HOME` via `os.ExpandEnv`. `GuestUser`/`GuestHome`: also `os.ExpandEnv` (`$USER` → host username, `$HOME` stays host home for nothing else; `/home/$USER` → `/home/<user>`).
- **Validate** (`Load` returns error): YAML parses; `ProfileName` inside `svm:` == `"default"`; each profile's nested `SVM_PROFILE_NAME` == its key; `SVM_SSH_AGENT ∈ {auto,on,off}` (reject others); `CPUs`, `Memory` parse as `int > 0`; `MountCwd ∈ {true,false,1,0,yes,no}` (case-insensitive, else error); every `Mount.Mode ∈ {rw,ro}`; no other validation (unknown keys tolerated, skipped).

## Phase 2 — smolvm runner + machine package

### Runner (`internal/smolvm/smolvm.go`)

```go
type CommandRunner interface {
	Run(ctx context.Context, cmd ...string) (stdout []byte, err error)   // captured output
	RunPassthrough(ctx context.Context, cmd ...string) error              // inherited stdin/stdout/stderr
	Which(name string) (string, bool)                                     // exec.LookPath
}

type CLI struct{ Stdin io.Reader; Stdout, Stderr io.Writer }

func (c *CLI) Run(ctx, cmd...) ([]byte, error)         // os/exec, exec.LookPath "smolvm" first; combined stderr included
func (c *CLI) RunPassthrough(ctx, cmd...) error
func (c *CLI) Which(name string) (string, bool)
```

`Run` prepends `smolvm` to the given args. `RunPassthrough` wires the process stdio directly. Both return an error that includes stderr text on non-zero exit for user messages. `Which("smolvm")` false ⇒ the smolvm-missing error path.

### Machine ops (`internal/machine/machine.go`)

```go
type Machine struct{ Name string `json:"name"`; State string `json:"state"`; Labels map[string]string `json:"labels"` }
```

Verify the `machine ls --json` element shape once against a live listing before finalizing (old bash reads `m["name"]`, `m["state"]`, `m["labels"]`; keep those JSON tags). Constants: managed label key `svm.managed` (value `1`); labels `svm.cwd`, `svm.image`, `svm.profile`, `svm.mounts`, `svm.mounts_hash`.

```go
func New(r smolvm.CommandRunner) *Client

func (c *Client) List(ctx) ([]Machine, error)                  // `machine ls --json`
func (c *Client) State(ctx, name string) (string, bool)        // state + exists ("missing" synth when absent → handled by callers)
func (c *Client) Label(ctx, name, key string) string           // "" if absent
func (c *Client) Managed(ctx) []Machine                        // filter svm.managed=="1"
func (c *Client) Ensure(ctx, eff *config.Effective, cwd, hostHome string, cfg *config.SVM, environ []string) (name string, err error)
func (c *Client) Exec(ctx, name, workdir, user string, tty bool, envPairs, secretVars []string, cmd ...string) error
func (c *Client) Stop(ctx, name string) error                   // `machine stop --name`, no --force (graceful)
func (c *Client) StopForce(ctx, name string) error              // `machine stop --name --force`
func (c *Client) Delete(ctx, name string) error                 // `machine delete --name <n> -f`
func (c *Client) DataDir(ctx, name string) (string, error)      // `machine data-dir --name`
func (c *Client) StatusCmd(ctx, name string) ([]byte, error)    // `machine status --name`
```

### Naming / pure helpers (`internal/machine/name.go`, `mounts.go`, `env.go`)

- `MachineName(prefix, profile, cwd string) string`: `prefix + "-" + profile + "-" + sanitize(base(cwd)) + "-" + first8(sha256(resolvedCwd))`. `sanitize`: lowercase, keep `[a-z0-9-]`, truncate 20, fallback `"root"`. `resolvedCwd` via `filepath.Abs` + `EvalSymlinks`.
- `ImageName(prefix, profile string) string` = `prefix + "-" + profile`. `ImagePath(dir, name)` = `dir/name.smolmachine`. Image dir constant: `~/.smolvms` (env override `SVM_IMAGE_DIR`; NOT a config-file key).
- `BuildMountSpecs(mounts []config.Mount, cwd string, mountCwd bool, hostHome, guestHome string) ([]string, error)`: returns `host:guest[:ro]` specs; skip a `ro` mount whose host dir is absent; `mkdir -p` (0755) missing `rw` host dirs (error → skip with warning, never fatal); skip entry whose host == cwd. Prepend `cwd:cwd` when `mountCwd`. Guest path resolution identical to old `lib/common.sh` (`~`, `~/x`, absolute, else relative to guestHome).
- `MountsJoin(specs []string) string` = `strings.Join(specs, ";")`.
- `MountsHash(specs []string) string` = first 16 hex of sha256 over `strings.Join(sorted(specs), "\n")`.
- `SecretEnvArgs(forward []string, environ []string) []string`: for each forward var matching `^[A-Za-z_][A-Za-z0-9_]*$` that is set in `environ`, emit `["--secret-env", var+"="+var]`.
- `GitEnvArgs(environ []string, gitName, gitEmail string) []string`: `-e TERM=<TERM|xterm-256color>`; `-e COLORTERM` when set; `-e GIT_AUTHOR_NAME/GIT_COMMITTER_NAME` and `_EMAIL` pairs when `gitName`/`gitEmail` non-empty (callers resolve via `GIT_AUTHOR_*` env first, then `git config --global user.name/email`, executed via `c.Run` and trimmed).
- `SSHAgentFlag(agent, sshAuthSock string) ([]string, error)`: `on`→`["--ssh-agent"]`; `auto|1|true|yes`→`["--ssh-agent"]` iff `sshAuthSock != ""`; `off|0|false|no`→`[]`; else error `invalid SVM_SSH_AGENT: <v> (use auto, on, or off)`.

### `Ensure` (old `svm_ensure_machine`, converted)

1. `name := MachineName(...)`; `image := ImagePath(dir, eff.ImageName)`.
2. Home-mount refusal: if `eff.MountCwd` and cwd == home-real or cwd async ancestor of home-real → error `refusing to mount <cwd> into a VM because it contains $HOME (...) ; cd into a project directory (or set SVM_ALLOW_HOME_MOUNT=1)` unless env `SVM_ALLOW_HOME_MOUNT==1`. Resolve home-real via `EvalSymlinks`.
3. `specs := BuildMountSpecs(...)`; `mountsLabel`, `mountsHash`.
4. `exists := State(name)`.
   - **missing**: require image file exists (else error `VM image not found: <path> (run 'svm build' first)`). Build create args exactly:
     `machine create --name <name> --from <image> --user <GuestUser> --cpus <CPUs> --mem <Memory> --label svm.managed=1 --label svm.cwd=<cwd> --label svm.profile=<Profile> --label svm.image=<ImageName> --label svm.mounts=<label> --label svm.mounts_hash=<hash> <netFields…> <sshArg…> <extraFields…> [ -v cwd:cwd ] -v <spec>… -- sleep infinity`
     (`netFields = strings.Fields(eff.NetFlags)`; `extraFields = strings.Fields(eff.ExtraFlags)`; `sshArg` from `SSHAgentFlag`). Set `created=true`, `state=stopped`.
   - **exists stopped + hash differs**: reconcile via `machine update` (same logic as old `svm_update_machine_mounts`): remove specs in old joined but not new (`--remove-volume <spec>`), add new-with-old (`-v <spec>`); then `--label svm.mounts=<new> --label svm.mounts_hash=<new>`. On any `--remove-volume` failure when the machine had an `svm.mounts` label → error `failed to update mounts for VM '<name>' (run 'svm reset' to recreate it)`.
   - **exists running + hash differs**: warn `mounts changed since VM '<name>' was created; stop it (svm stop) and relaunch to apply the new mounts`.
5. If not running → `machine start --name <name>`.
6. If created and `~/.gitconfig` exists → `machine cp <home>/.gitconfig <name>:<GuestHome>/.gitconfig` then `machine exec --name <name> chown <GuestUser>:<GuestUser> <GuestHome>/.gitconfig` (both ignore failure).
7. Return `name`.

### `Exec`

`machine exec --name <name> [--workdir <workdir>] --user <user> [-i] [-t] (<envPairs…>) (--secret-env …) <cmd…>` via `RunPassthrough`. `-i` always; `-t` iff `tty` (stdin and stdout are terminals — detect with `internal/cli` passing a bool derived from `os.File` stats of the passed readers/writers). No `--` separator (current smolvm `exec` takes a bare command list; `--` would be forwarded literally). Env pairs = `GitEnvArgs` result; secrets = `SecretEnvArgs` result expanded to `--secret-env VAR=VAR`.

## Phase 3 — CLI dispatch + commands

`internal/cli/cli.go`:

```go
func Run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, environ []string, getwd func() (string, error)) int
type App struct {
	Runner  smolvm.CommandRunner
	Cfg     *config.SVM
	Environ []string
	Home    string
	WorkDir string
	In      io.Reader; Out, Err io.Writer
}
```

`Run` returns an exit code: 0 success, 1 user/operation error, 2 usage error. Unknown command → stderr `svm: error: unknown command: <x>` + root help, exit 2.

**Reserved-word precedence**: recognize these exact first-arg tokens before profile lookup — `build`, `images`, `disks`, `ls`, `status`, `sh`, `exec`, `stop`, `rm`, `clean`, `reset`, `config`, `profile`, `quickstart`, `help`, `auto-complete`, `shell-source`, `-h`, `--help`, `--version`. Any other first token resolves as a profile name (`svm <profile>`); unknown → error listing `svm profile` output.

**Bootstrap gate**: if config file `~/.config/svm/config.yaml` is missing, run Phase 4 bootstrap first, EXCEPT for these no-config commands which must not create anything: `help`, `config defaults`, `quickstart` (and their `help` subcommands). Bootstrap also performs the `smolvm` presence check (error+exit 1 if missing).

### Command table (exact behavior)

| Command | Behavior |
|---|---|
| `svm` | == `svm sh bash` |
| `svm sh` | == `svm sh bash` |
| `svm sh bash` | Ensure default-profile VM for cwd; `Exec(..., "bash", "-l")` interactive |
| `svm sh help` | print `shell help` text (bash/help usage) |
| `svm sh <other>` | error `usage: svm sh [bash|help]`, exit 2 |
| `svm quickstart` | print quickstart text (shared const used by bootstrap), exit 0 |
| `svm exec <cmd…>` | strip leading `--`; require ≥1 arg (else usage); Ensure default VM; `Exec(..., cmd…)`; leaves VM running |
| `svm help` | root help (PLAN.md help surface, corrected wording) |
| `svm ls [--all]` / `svm ls help` | `Managed()` unless `--all`; table columns `NAME PROFILE STATE CWD IMAGE` (only managed filter differs); empty → `No smolvm VMs managed by svm. Run <profile>, or svm sh bash, to create one.` |
| `svm status [name]` | no arg → `MachineName(default)`; missing → `No VM for <cwd> (<name>).` + hint; else print `machine status --name` stdout |
| `svm rm [name|--all]` / `rm help` | `--all` → stop+delete every `Managed()`; no arg → cwd default VM; missing → `No VM named <x>.`; else stop (ignore err) then `Delete` |
| `svm stop [name|--all]` | `--all` → stop each running managed machine, skip+warn non-running; single: running→stop, else `VM <x> is not running (<state>).`; missing→`No VM named <x>.` |
| `svm clean` | for each `Managed()`: running→`VM <x> is running; skipping (use 'svm stop <x>' first).`; else `Delete` + `Deleted VM <x>.` |
| `svm reset [profile?]` | delete cwd's default-profile VM (stop then delete); missing→`No VM for <cwd> (<name>).`; else `VM <name> removed; it will be recreated from the current image on next launch.` (no profile arg: reset is default-profile only) |
| `svm images` | list `<imageDir>/*.smolmachine` → `NAME PATH` (+ size+build time like old): `%-16s %-8s %-20s %s`; empty dir → `No images yet (~/.smolvms does not exist). Run 'svm build'.` |
| `svm disks [--all]` | same managed filter; per VM: `NAME SIZE STATE CWD`, size = `dirSizeKiB(data-dir)` for non-default names; footer `shared image(s):` per image file + `total VM disk: <human> across <N> VMs` |
| `svm build [profile]` / `build help` | Phase 5 |
| `svm config` | == `svm config default` (effective resolved config for `default`, YAML to stdout) |
| `svm config defaults` | print `config.Defaults()` as YAML (no file, no env) |
| `svm config validate` | parse+validate; success → `config is valid`; else each error line to stderr, exit 1 |
| `svm config <profile>` | unknown → error `unknown profile: <p>`; else effective resolved config YAML |
| `svm config help` | config help text |
| `svm profile` / `svm profile help` | list profile names, `default` first, one per line |
| `svm <profile> [args…]` | Ensure profile VM for cwd; `Exec(..., eff.DefaultExe, args…)`; **after Exec returns (any exit code/signal), `StopForce` the VM** (preserves old agent-launcher "stop on exit"); propagate Exec's exit code |
| `svm auto-complete <shell>` | Phase 3 completion |
| `svm shell-source <shell>` | Phase 3 shell-source |

`svm <profile>` + `svm exec`/`svm sh bash` all go through `Ensure`; `svm exec`/`svm sh bash` leave the VM running; `svm <profile>` stops it on exit (old `bin/smolvm-agent` behavior).

Human-size helper (KiB → `K`/`M`/`G`, one decimal) ports old `svm_human_size`; `dirSizeKiB` = recursive `filepath.WalkDir` sum in KiB (`disks` only).

### shell-source (`internal/cli/shellsource.go`)

`svm shell-source bash|zsh|fish` (no arg or unknown → usage, exit 2). Emits, to stdout:
- For each named profile from `Cfg.Profiles()` (skipping `default`), a launcher: bash/zsh `pi() { svm pi "$@"; }` / fish `function pi; svm pi $argv; end`. Always unalias the name first (zsh-safe): `unalias <p> 2>/dev/null || true`.
- Static short aliases: `svmbuild='svm build'`, `svmclean='svm clean'`, `svmimages='svm images'`, `svmls='svm ls'`, `svmstatus='svm status'`, `svmsh='svm sh bash'`, `svmstop='svm stop'`, `svmrm='svm rm'`, `svmreset='svm reset'`, `svmdisks='svm disks'` (bash/zsh `alias`s; fish `alias`).
`svm shell-source help` prints setup instructions (add `source <(svm shell-source bash)` to rc). `svm` is invoked bare (assumed on PATH).

### auto-complete (`internal/cli/completion.go`)

`svm auto-complete bash|zsh|fish`; static, generated from the reserved-word list + `Cfg.Profiles()` for the profile/call sites. bash → `_svm` completion function over `COMP_WORDS`; zsh → `_svm` with `_arguments`; fish → `complete` lines. `svm auto-complete help` → setup instructions. Coverage is top-level commands + subcommand `help` + `--all` for `ls|disks|stop|rm` + profile names for `svm`, `svm profile`, `svm build`, `svm config`.

### help text (`internal/cli/help.go`)

Root help is a literal const matching PLAN.md's surface (types fixed: `valildate`→`validate`, `config.yml`→`config.yaml`) listing every command above and per-command `help` subcommands. Keep phrasing close to the supplied listing.

## Phase 4 — bootstrap / first launch

`internal/config/bootstrap.go`:
```go
func Bootstrap(home string, environ []string, out, errOut io.Writer) error
func ConfigPath(home string) string            // home + "/.config/svm/config.yaml"
func ProvisionDir(home string) string          // home + "/.config/svm/provision"
func ImageDir(home string) string              // $SVM_IMAGE_DIR if set else home + "/.smolvms"
func LogDirFor(cfg *SVM, home string) string   // expanded SVM_LOG_DIR
```

Only when `ConfigPath` does not exist:
1. `exec.LookPath("smolvm")` → missing → stderr `svm: error: smolvm is not installed or not on PATH`, exit 1.
2. `MkdirAll` (0755): `~/.config/svm`, `~/.config/svm/provision`, `ImageDir(home)`, `LogDirFor(defaults)` (log dir uses built-in default `$HOME/.local/logs/svm` since config does not exist yet).
3. `os.WriteFile` the embedded `config.yaml` and `default.sh` verbatim (0644); skip if exists (idempotent).
4. Print quickstart text to stdout (locations of config.yaml/provision/default.sh + example commands from README: `svm build`, then `svm sh bash`, `pi`, `oc`, `omp`, `maki`).

Bootstrap is invoked from `cli.Run` per the gate. Quickstart text is a shared const also returned by `svm quickstart`.

### Embedded assets (`internal/embedded/assets/`)

`config.yaml` — canonical built-in default, written on first launch. The asset is stored and written **verbatim**, so every PLAN.md comment survives on disk (program-generated output — `svm config`, `svm config defaults` — is marshaled without comments). Exact content:

```yaml
svm:
    # Name of the default profile when none is given
    # this is hard coded in the app and only listed here for reference. i.e. "$SVM_IMAGE_NAME_PREFIX-default-<project>-<random>"
    SVM_PROFILE_NAME: "default"

    # Name of the exe to run on 'svm' or 'svm sh'
    SVM_DEFAULT_EXE: "bash"

    # Where the provision script lives for this profile. 
    # all scripts concatenated together, in the order listed below.
    SVM_PROVISION_SCRIPTS: ["~/.config/svm/provision/default.sh"]

    # Name prefix of svm managed VMs. i.e. "svm-$SVM_PROFILE_NAME-<project>-<random>"
    SVM_IMAGE_NAME_PREFIX: "svm"

    # Automount the current working directory or not
    SVM_MOUNT_CWD: "true"

    # Where the logs are written
    SVM_LOG_DIR: "$HOME/.local/logs/svm"

    # Prefix for the persistent machines created per working directory.
    SVM_MACHINE_PREFIX: "svm"

    # Resources given to each machine.
    SVM_CPUS: "4"
    SVM_MEMORY: "8192"

    # Network flags passed to `smolvm machine create`.
    # Examples: "--net", "--net --block-private", "--net --allow-host api.anthropic.com --allow-host api.openai.com"
    SVM_NET_FLAGS: "--net"

    # SSH agent forwarding: auto (when SSH_AUTH_SOCK is set), on, or off.
    SVM_SSH_AGENT: "auto"

    # Extra flags appended to `smolvm machine create` (space separated).
    SVM_EXTRA_FLAGS: ""

    # User and HOME inside the guest image (created by build/provision.sh).
    SVM_GUEST_USER: "$USER"
    SVM_GUEST_HOME: "/home/$USER"

    # Base image used by `svm build`.
    SVM_BASE_IMAGE: "debian:12"

    MOUNTS: [
        - [~/.agents, .agents, rw]
        - [~/.claude, .claude, rw]
        - [~/.config/git, .config/git, rw]
        - [~/.config/gh, .config/gh, rw]
    ]

    # if these are set on the host, the forward to the VM
    FORWARD_ENV_VARS: [
        - ANTHROPIC_API_KEY
        - ANTHROPIC_AUTH_TOKEN
        - ANTHROPIC_BASE_URL
        - OPENAI_API_KEY
        - OPENAI_BASE_URL
        - GEMINI_API_KEY
        - GOOGLE_API_KEY
        - OPENROUTER_API_KEY
        - DEEPSEEK_API_KEY
        - MISTRAL_API_KEY
        - TAVILY_API_KEY
        - FIRECRAWL_API_KEY
        - BRAVE_SEARCH_API_KEY
        - SOFYA_API_KEY
        - TYPESAFE_API_KEY
        - GH_TOKEN
        - GITHUB_TOKEN
        - LINEAR_API_KEY
        - NOTION_API_TOKEN
    ]

    # named profiles can override default values above
    PROFILES: [
        - omp: {
            SVM_PROFILE_NAME: omp,
            SVM_DEFAULT_EXE: omp,
            MOUNTS: [
                - [~/.omp, .omp, rw]
            ],
            FORWARD_ENV_VARS: [
                MY_ENV_VAR
            ]
        }
        - pi: {
            SVM_PROFILE_NAME: pi,
            SVM_DEFAULT_EXE: pi,
            MOUNTS: [
                - [~/.pi, .pi, rw]
            ],
            FORWARD_ENV_VARS: [
                MY_ENV_VAR
            ]
        }
        - oc: {
            SVM_PROFILE_NAME: oc,
            SVM_DEFAULT_EXE: opencode,
            MOUNTS: [
                - [~/.config/claude, .config/claude, rw]
                - [~/.config/opencode, .config/opencode, rw]
                - [~/.local/share/opencode, .local/share/opencode, rw]
                - [~/.local/state/opencode, .local/state/opencode, rw]
                - [~/.cache/opencode, .cache/opencode, rw]
            ]
        }
        - maki: {
            SVM_PROFILE_NAME: maki,
            SVM_DEFAULT_EXE: maki,
            MOUNTS: [
                - [~/.config/maki, .config/maki, rw]
                - [~/.local/share/maki, .local/share/maki, rw]
                - [~/.local/state/maki, .local/state/maki, rw]
                - [~/.cache/maki, .cache/maki, rw]
                - [~/.local/logs/maki, .local/logs/maki, rw]
            ]
        }
    ]
```
(Base MOUNTS = the 4 shared dirs from the PLAN.md sample; `~/.config/claude` moves into the `oc` profile so every legacy `config/mounts.conf` dir stays mounted — 16 entries total.)

`default.sh` — verbatim:
```sh
#!/usr/bin/env bash
# Default profile provision script for svm.
# Runs inside the build VM (as root) after the base toolchain/agents install.
# Add extra packages/tools for the default profile here.
set -euo pipefail
# apt-get install -y --no-install-recommends <package>
# npm install -g <package>
```

`provision.sh` — the current `build/provision.sh` content, with the user-creation block parameterized (Phase 5).

## Phase 5 — build orchestration (`internal/buildimg/build.go`)

```go
func Build(ctx, r smolvm.CommandRunner, cfg *config.SVM, eff *config.Effective, home string, environ []string, out, errOut io.Writer, keep bool) error
func publish(imageDir, imageName, sidecarPath string) error
```

### Algorithm (`svm build [profile]`)

1. Require smolvm (error/exit 1 if absent).
2. Targets: arg → single profile (unknown → `unknown profile: <p>`); no arg → **all** profiles in order (`default` first, then `Profiles()`).
3. Provision the **default** profile first if it is a target (or if it's needed as the template for identical-script profiles): see 5. For each distinct effective-provision-script set beyond default, provision a dedicated build VM.
4. Per build VM:
   - name `svm-build-<profile>-<unixnano>`, tmpdir `os.MkdirTemp(os.TempDir(), "svm-build.")`.
   - `machine create --name <bm> --image <eff.BaseImage> --net --cpus 4 --mem 4096`; `machine start --name <bm>`.
   - `machine cp <embedded>/provision.sh <bm>:/tmp/provision.sh` — write the embedded bytes to `<tmpdir>/provision.sh` then `cp`.
   - `machine exec --name <bm>` + `-e SVM_GUEST_USER=<eff.GuestUser> -e SVM_GUEST_HOME=<eff.GuestHome>` + version `-e` pairs (any set among `PI_VERSION`, `OPENCODE_VERSION`, `OMP_VERSION`, `MAKI_VERSION`, `GH_VERSION`, `NTN_VERSION`, `SMOLVM_VERSION`) + `bash /tmp/provision.sh`.
   - Concatenate the profile's effective `ProvisionScripts` (read host files in order, join with `\n`) → `<tmpdir>/profile-provision.sh`; `machine cp` → `<bm>:/tmp/profile-provision.sh`; `machine exec --name <bm> bash /tmp/profile-provision.sh`.
   - `machine stop --name <bm>`; `pack create --from-vm <bm> --no-sign --cpus <eff.CPUs> --mem <eff.Memory> -o <tmpdir>/out`; require `<tmpdir>/out.smolmachine` else error `packing failed: no .smolmachine produced`.
   - `publish`: write `<sidecar>` to `<imageDir>/<imageName>.smolmachine.tmp.<pid>` then `os.Rename` (atomic, same fs); error `invalid image name: <n>` for names that are empty or contain `/`.
   - cleanup: unless `keep` (`SVM_BUILD_KEEP=1`), `machine stop --name <bm> --force` (ignore) + `machine delete --name <bm> -f` (ignore) + `os.RemoveAll(tmpdir)`.
5. **Same-script reuse**: when building **all** profiles, only provision the default VM once; for each named profile whose effective `ProvisionScripts` host-path list (after expansion, order-sensitive) **equals** the default profile's list, skip a dedicated VM and `publish` a **copy** of the just-built `svm-<default>.smolmachine` under `<imageName>.smolmachine` (file copy, not hardlink — a later default rebuild must not alter profile images). Named profiles with a *different* script list get a dedicated VM (step 4). `svm build <profile>` never reuses: it always provisions+packages that one profile.
6. Log each step via the logging helper (`svm: creating build VM '…'`, `provisioning …`, `packing image from build VM`, `published image: <path>`), mirroring to stderr + log file.

### provision.sh parameterization

In the embedded copy only, replace the hardcoded `dev`/`/home/dev` user block with an env-driven version: read `SVM_GUEST_USER` (default `dev`) and `SVM_GUEST_HOME` (default `/home/<user>`); rename `node`→target when present else create user (uid 1000); `usermod -s /bin/bash`; create `$SVM_GUEST_HOME/.config`; chown home; sudoers `NOPASSWD:ALL` for target. Keep every other block verbatim (apt, gh, ntn, mise, go/rust/python/node/task/uv, pi/opencode/omp/maki/smolvm installs, cleanup, version dump). The legacy `build/provision.sh` file keeps its `DEPRECATED_FILE` comment and is NOT read at runtime.

## Phase 6 — Taskfile + tests

### `Taskfile.yaml` (Task v3 schema)

```yaml
version: '3'
tasks:
  env-check:
    desc: verify host deps (go, smolvm, git, task)
    cmds:
      - sh -c 'for c in go smolvm git task; do command -v "$c" >/dev/null || { echo "missing: $c"; exit 1; }; done; go version; smolvm --version'
  build:
    desc: build the svm binary
    deps: [env-check]
    cmds: [go build -o ./svm .]
  clean:
    cmds: [rm -f ./svm, go clean]
  test:
    cmds: [go vet ./..., go test ./...]
  run:
    cmds: [go run . {{.CLI_ARGS}}]
```

### Test matrix (`*_test.go` in each package; fake `smolvm.CommandRunner` records every invocation and returns scripted JSON/output; use `t.Setenv`, temp `$HOME`)

- **config**: defaults load; each scalar `SVM_*` key read from YAML; each scalar overridden by env (set vs empty vs profile override precedence); list fields NOT env-overridden; merge/dedupe of `MOUNTS`+`FORWARD_ENV_VARS`; `PROVISION_SCRIPTS` replace-vs-inherit; `~`/`$USER`/`$HOME` expansion; invalid SSH_AGENT / CPUs≤0 / bad mount mode / profile-name mismatch → errors; profile ordering (`default` first); `svm config`/`defaults`/`<profile>` YAML output equality.
- **machine**: `MachineName` sanitization + determinism (upper, 21+ chars, `/`, empty → `root`); `ImageName`/`ImagePath`; `BuildMountSpecs` (ro-skip, rw-create, `~`, cwd dedupe, mountCwd on/off); `MountsHash`/`Join`; `SecretEnvArgs` (set vs unset vs invalid name); `SSHAgentFlag` (on/auto+sock/off/invalid); `GitEnvArgs` (TERM/COLORTERM/git identity); `Ensure` happy path + home-mount refusal + missing image + reconcile-on-stopped + running-warning; `Exec` arg assembly.
- **cli**: dispatch for every command in the table — happy path and bounds: empty `svm` (== sh bash), `svm exec` with 0 args, `svm sh <other>`, unknown command, unknown profile (lists profiles), `--all` with zero managed machines, rm/stop/reset on missing machine, `ls` empty; `svm <profile>` passes args + `StopForce` called after exec + exit-code propagation with a fake runner returning exit 1; `images` empty dir; `disks` total; `config validate` ok/errors; `shell-source`/`auto-complete` golden-contains; `quickstart`/`help` constants; reserved-word vs profile-name collision.
- **bootstrap**: fresh temp `$HOME` → `svm ls` creates config.yaml, provision/default.sh, image dir, log dir, prints quickstart; second call creates nothing more; `svm help`/`config defaults`/`quickstart` do NOT bootstrap; smolvm missing (runner `Which` false) → exit 1 message.
- **buildimg** (fake runner): create/start/cp/exec×2/stop/pack arg-sequence assertions; per-profile output names; all-profiles same-script reuse (assert no second build VM); `SVM_BUILD_KEEP=1` skips delete; publish atomic tmp+rename; missing sidecar → error.

## Critical files & anchors

- `lib/common.sh` — source of truth for naming, mount expansion, reconciliation, env/ssh-arg, gitconfig logic to port; re-read `svm_machine_name_for_cwd`, `svm_collect_config_mount_specs`, `svm_ensure_machine`, `svm_exec_in_machine`, `svm_update_machine_mounts`.
- `bin/svm` — port each `cmd_*` into `internal/cli`; exact stderr/empty-state strings.
- `build/provision.sh` / `build/build-image.sh` — content for the embedded provision.sh and the build orchestrator steps/version env var list.
- `config/mounts.conf` + `config/env.list` — full shared+per-agent mount set from `mounts.conf`; the embedded `config.yaml` forwards the 19 PLAN.md sample env names (a subset of the legacy `env.list`, per decision).
- `smolvm machine create --help` / `machine exec --help` / `machine update --help` / `pack create --help` — verify flag names used above (`--from`, `--user`, `--cpus`, `--mem`, `--label`, `-v/--volume`, `--net`, `--ssh-agent`, `--secret-env`, `--workdir`, `--from-vm`, `-o/--output`, `--no-sign`, `--remove-volume`); re-read before wiring args.

## Verification

Commands (cwd = repo root; `task`, `go`, `smolvm` verified present):

1. `task env-check` → exit 0, prints `go …`/`smolvm …` versions.
2. `task build` → creates `./svm`; `./svm --version` prints a version string.
3. `task test` → `go vet ./...` clean; `go test ./...` all packages green (covers the full matrix above).
4. `./svm help` → root help matches the command table; `./svm config defaults` prints the embedded defaults without touching `~/.config/svm`.
5. Fresh-HOME e2e (deterministic, seconds):
   `H=$(mktemp -d) HOME=$H ./svm ls` → exit 0; asserts `$H/.config/svm/config.yaml`, `$H/.config/svm/provision/default.sh`, `$H/.smolvms`, `$H/.local/logs/svm` created + quickstart printed; `HOME=$H ./svm ls` again → no rewrite (compare mtimes).
6. Real-smolvm smoke (manual, minute-scale, on this host): `./svm build default` → publishes `~/.smolvms/svm-default.smolmachine`; then `./svm images`, `./svm ls`, `./svm status`, `./svm disks`; `./svm exec echo ok` (after a VM is created) prints `ok`. This is the only step that spawns actual VMs.

## Assumptions & contingencies

- Config file canonical name/path: `~/.config/svm/config.yaml`. The PLAN.md help's `config.yml`/`valildate` are treated as typos; use `config.yaml`/`validate` everywhere (a `config.yml` is never read).
- Guest user names the *guest* account, still uid 1000 (same as old `dev`) — only the name/home are configurable; mount ownership follows smolvm's virtiofs id mapping as before.
- `SVM_IMAGE_DIR` stays an env-only override (`~/.smolvms` default), absent from the YAML, preserving old `~/.smolvms` and the sample config's key set.
- `smolvm machine ls --json` element shape: if a live listing shows different field names than `name`/`state`/`labels`, adjust the `Machine` json tags to match before finalizing `List`/`State`/`Label` (single place).
- `smolvm machine exec` does not accept a `--` separator in the installed version; if a targeted-smolvm version requires it, add `--` in `Exec` only (one place).
- If `SVM_PROVISION_SCRIPTS` lists a path that does not exist at build time, `Build` errors with `provision script not found: <path>` (do not silently skip) — unless the profile is covered by the same-script reuse path, where the default list is already resolved.
