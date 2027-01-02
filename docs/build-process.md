# How `svm build` works

`svm build` turns a profile definition into a ready-to-run base image: a
self-contained `.smolmachine` pack that later launches (`svm <profile>`,
`svm sh`, `svm exec`) use to spin up VMs without re-provisioning.

This is a deliberate optimization. Every `svm` launch creates its VM from a
*pre-built* pack instead of pulling `debian:12` and installing the agent
toolchain on demand, which would take minutes each time.

## Terminology — read this first

These four words are easy to conflate, and most confusion about the build
process comes from doing so:

| Word | What it is | Example |
|---|---|---|
| **base image** | A registry OCI image pulled by smolvm. The starting point for every build. Configured by `SVM_BASE_IMAGE`. | `debian:12` |
| **image / pack** | The output of `svm build`: a `.smolmachine` file you can create a machine `--from`. One per profile. | `svm-omp.smolmachine` |
| **machine / VM** | A named smolvm machine, created `--from` a pack for one directory + profile. This is what `svm ls` lists. | `svm-omp-myrepo-a1b2c3d4` |
| **overlay** | Each machine's own persistent rootfs disk. Changes made inside a machine land here, never back in the pack. | smolvm-managed |

## What building does

```mermaid
flowchart TD
    A["svm build<br/>(no arg = all; or one profile)"] --> B["For each target profile:<br/>resolve its Effective config"]
    B --> C["create a fresh build VM from SVM_BASE_IMAGE<br/>(smolvm machine create --image debian:12<br/>--net --cpus 4 --mem 4096)"]
    C --> D["start the build VM"]
    D --> E["machine cp the concatenated provision scripts<br/>(default.sh + <profile>.sh, in list order)"]
    E --> F["run the script inside the VM (as root):<br/>install shared toolchain + the agent binary"]
    F --> G["mkdir the guest mount dirs so machine start<br/>does not mount over missing paths"]
    G --> H["stop the VM"]
    H --> I["pack create --from-vm --no-sign<br/>--cpus eff.CPUs --mem eff.Memory -o out"]
    I --> J["publish out.smolmachine →<br/>~/.local/share/svm/images/svm-<profile>.smolmachine<br/>(atomic: write tmp file, then rename)"]
    J --> K["delete the build VM and the /tmp dir<br/>(kept only if SVM_BUILD_KEEP=1)"]
```

The flags that matter:

- The build VM is created with a **fixed** shape (`--cpus 4 --mem 4096`) because
  it only runs the provision script — those are build-time resources.
- The pack itself is generated with `--cpus eff.CPUs --mem eff.Memory`, i.e. the
  profile's configured machine limits. The pack carries these as the *defaults*
  for machines created from it (a cap, not a reservation).
- `--no-sign` skips code-signing (a no-op on this platform, required elsewhere).
- Only the `out.smolmachine` sidecar is published. The `out` stub executable
  smolvm also produces is discarded with the temp dir.

## All artifacts

### Inputs (consumed, unchanged)

| Artifact | Path | Notes |
|---|---|---|
| Config | `~/.config/svm/config.yaml` | Profiles, provision-script lists, `SVM_BASE_IMAGE`, image dir, resources |
| Provision scripts | `~/.config/svm/provision/*.sh` | Concatenated in list order; `default.sh` always first |
| Base image | smolvm image cache | Pulled from `SVM_BASE_IMAGE` (`debian:12`) on first build, cached after |
| Version pins | host env | `OMP_VERSION`, `PI_VERSION`, `OPENCODE_VERSION`, `MAKI_VERSION`, `GH_VERSION`, `NTN_VERSION`, `SMOLVM_VERSION` — forwarded only when set |

### Transient (created, then deleted)

| Artifact | Path | Lifetime |
|---|---|---|
| Build VM | smolvm machine `svm-build-<profile>-<unixnanos>` | Stopped and deleted at the end (kept if `SVM_BUILD_KEEP=1`) |
| Concatenated script | `/tmp/svm-build.<rand>/provision.sh` | Removed with the temp dir |
| Pack stub + sidecar | `/tmp/svm-build.<rand>/out` and `out.smolmachine` | `out` discarded; `out.smolmachine` is the input to the publish step |

### Output (persists)

| Artifact | Path | Notes |
|---|---|---|
| Published image | `~/.local/share/svm/images/svm-<profile>.smolmachine` | One per profile; overwritten on rebuild |

The image directory is configured by `SVM_IMAGE_DIR`
(default `~/.local/share/svm/images`).

## Provision-script composition

Every profile is built by serializing `SVM_PROVISION_SCRIPTS` into one shell
script, in list order, and running it as root inside the build VM.

- `default.sh` (227 lines) installs the shared toolchain: apt packages,
  `gh`, the Notion CLI, `mise` + Go/Rust/Python/Node/task/uv, and smolvm
  itself. Every profile inherits this via its script list.
- Each agent profile adds a small script (9–41 lines) that installs exactly
  one binary to `/usr/local/bin`: `omp.sh`, `pi.sh`, `oc.sh`, `maki.sh`.

So a profile is *not* built on top of another VM — the "inheritance" is at the
script level, not the VM level. The `default` profile builds only `default.sh`
(it runs `bash`, no agent binary).

### Version pinning

Each agent script reads `${NAME_VERSION:-latest}`, so the build can pin a
release from the host. The names are forwarded into the build VM by `svm build`
(via the build-version env). With no pin, `latest` is resolved inside the
provision script and checksums are verified.

## Build reuse (a subtlety)

When building **all** profiles, a named profile whose provision-script list is
*identical* to the default's would re-use the default pack by file copy rather
than provisioning again. This is a safety net for a future profile that adds no
agent script; none of the shipped profiles (`omp`, `pi`, `oc`, `maki`) trigger
it today — each has a distinct script list, so each gets a real build. Building
a single profile (`svm build <profile>`) always provisions that profile.

## Naming: images vs machines

This is a frequent source of confusion. **The two namespaces are separate.**

- **Image (pack) name** — `SVM_IMAGE_NAME_PREFIX + "-" + profile`, no directory
  involved:

  ```
  ~/.local/share/svm/images/svm-default.smolmachine
  ~/.local/share/svm/images/svm-omp.smolmachine
  ~/.local/share/svm/images/svm-pi.smolmachine
  ~/.local/share/svm/images/svm-oc.smolmachine
  ~/.local/share/svm/images/svm-maki.smolmachine
  ```

- **Machine (VM) name** — `SVM_MACHINE_PREFIX + "-" + profile + "-" +
  sanitized_cwd_basename + "-" + first 8 hex of sha256(resolved_cwd)`:

  ```
  svm-omp-myrepo-a1b2c3d4
  ```

So **image names never contain the cwd**. The cwd-derived hash you see in
`svm ls` is in the *machine* name.

The machine name embeds the cwd because a machine is a per-directory sandbox:
the resolved cwd is part of its identity, so two projects each get their own
`svm-omp-*` VM that can run at the same time, and the same logical directory
always maps back to the same machine (symlinks are resolved first).

## Where things live

```text
$HOME/
├── .config/svm/config.yaml        # svm config (profiles, mounts, image dir, …)
├── .config/svm/provision/*.sh     # build scripts — the source of truth for a build
├── .local/share/svm/images/       # svm output: built .smolmachine packs
│   └── svm-<profile>.smolmachine
├── .local/logs/svm/svm.log        # svm's own log
├── .local/share/smolvm/           # smolvm state (agent rootfs, volume store)
└── .cache/smolvm/vms/             # smolvm per-VM state + shared pack store (_shared)
```

Nothing smolvm creates ever lands in your project directory. smolvm keeps its
state in its own default directories, and svm keeps its config/packs/logs under
`~/.config/svm`, `~/.local/share/svm`, and `~/.local/logs/svm`.

## FAQ

### Does building a profile use the default VM as a base?

No. Each profile provisioned gets its **own fresh build VM**, created from
`SVM_BASE_IMAGE` (`debian:12`), not from another VM. What is shared is:
(a) the same base image, and (b) `default.sh`, which is prepended to every
profile's script list. The `default` profile is only special for build *order*
(built first) and as a potential copy source for a profile with an identical
script list — never as a running base.

### Why are all the images roughly the same size?

Because `default.sh` — the shared tooling (apt packages, `gh`, Notion CLI,
`mise` with Go/Rust/Python/Node/task/uv, and smolvm) — dominates the pack, and
it is included in **every** profile. Each agent script adds one small binary on
top. So all five `.smolmachine` files are "common toolchain + a few MB," hence
nearly equal in size. A pack is a full self-contained snapshot, not a delta from
another profile.

### Why do the image names reference the cwd?

They don't. Image names are `svm-<profile>`; the cwd-derived suffix
(`-<dirname>-<hash8>`) is on *machine* names in `svm ls`. See "Naming: images
vs machines" above.

### Why do I see no smolvm files in my project directory?

smolvm stores machines, caches, and the database under its own directories
(Linux: `~/.local/share/smolvm` and `~/.cache/smolvm/vms`; macOS uses the
`~/Library/…` equivalents). svm stores config and packs under `~/.config/svm`
and `~/.local/share/svm/images`. Your project directory is only
**bind-mounted into** the VM (`-v <cwd>:<cwd>`), so the guest reads and writes
your files live — nothing is copied into the project and smolvm never writes VM
state there.

### What does `svm reset vm` do?

`svm reset vm` stops and deletes the machine for the **current directory** (and
the default profile, or `--profile <name>`), then reports that the next launch
will recreate it. It does *not* touch images or config. Use it after `svm build`
to make an existing directory pick up the newly built pack — existing machines
keep the pack they were created from until they are removed.

Three related commands share the `svm reset` verb:

| Command | Effect |
|---|---|
| `svm reset vm` | Delete this directory's machine (recreated from the current image on next launch) |
| `svm reset config` | Back up `config.yaml` to `<file>.<timestamp>.bak` and restore the embedded default |
| `svm reset scripts` | Back up and restore `~/.config/svm/provision/*.sh` from the embedded copies |

### Why a new VM per project directory — can't we reuse the omp/pi VM and swap mounts?

Possible in principle, but it would fight the design on several fronts:

1. **Identity.** A machine is keyed by (cwd + profile); the cwd is in the name
   and in the mount fingerprint (`svm.mounts` / `svm.mounts_hash` labels).
   Swapping mounts into one shared VM means mutating that identity, and mounts
   on a *running* VM cannot be changed (svm only reconciles a stopped VM).
2. **Concurrency.** Per-directory VMs let two projects run `svm omp`
   simultaneously. One shared VM could only be used by one project at a time.
3. **Stop-on-exit.** `svm <profile>` (and each agent launcher) stops *its* VM
   when the agent exits. A shared VM would be stopped out from under any other
   project using it.
4. **Isolation.** The whole point of the wrapper is sandboxing: each directory
   gets a clean toolchain/state boundary. A shared VM would leak installed
   packages and guest state across projects.

Within a single directory the VM **is** reused across launches — it persists
under the same name, stops on agent exit (`svm <profile>`) or stays running
(`svm sh` / `svm exec`), and is recreated only if you `svm reset vm` / `svm rm`
or the mounts change on a stopped VM.

### Rebuilding and "run 'svm build' first"

- `svm build` overwrites the `.smolmachine` packs; it never touches existing
  machines. Run `svm reset vm` (or `svm rm --all`) so a project's next launch
  recreates from the new pack.
- A launch whose machine does not exist yet requires the profile's pack to be
  present; otherwise svm fails with `VM image not found … (run 'svm build'
  first)`.
- `svm images` lists the packs in the image directory; `svm disks` reports
  per-machine disk usage plus the shared image sizes.

### Inspecting a failed build

Set `SVM_BUILD_KEEP=1` before `svm build` to keep the build VM (named
`svm-build-<profile>-<timestamp>`) and its `/tmp/svm-build.*` directory for
debugging, instead of having them deleted on completion.
