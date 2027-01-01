#!/usr/bin/env bash
# DEPRECATED_FILE: superseded by the Go rewrite (internal/). Kept only as rewrite reference; do not extend or execute.
# shellcheck shell=bash
# Shared helpers for the smolvm agent sandbox scripts. Bash 3.2 compatible.

if [ -z "${SMOLVM_HOME:-}" ]; then
  SMOLVM_HOME="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
fi
export SMOLVM_HOME

# shellcheck source=../config/smolvm.conf
. "$SMOLVM_HOME/config/smolvm.conf"

SMOLVM_MOUNTS_FILE="${SMOLVM_MOUNTS_FILE:-$SMOLVM_HOME/config/mounts.conf}"
SMOLVM_ENV_FILE="${SMOLVM_ENV_FILE:-$SMOLVM_HOME/config/env.list}"

svm_info() { printf 'svm: %s\n' "$*" >&2; }
svm_die() { printf 'svm: error: %s\n' "$*" >&2; exit 1; }

svm_trim() {
  printf '%s' "$1" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//'
}

svm_require_smolvm() {
  command -v smolvm >/dev/null 2>&1 || svm_die "smolvm is not installed or not on PATH"
}

svm_require_python() {
  command -v python3 >/dev/null 2>&1 || svm_die "python3 is required (used to read smolvm's JSON output)"
}

svm_image_path() {
  local name="${1:-$SMOLVM_IMAGE_NAME}"
  printf '%s/%s.smolmachine\n' "$SMOLVM_IMAGE_DIR" "$name"
}

svm_require_image() {
  local img
  img="$(svm_image_path "${1:-$SMOLVM_IMAGE_NAME}")"
  [ -f "$img" ] || svm_die "VM image not found: $img (run 'svm build' first)"
}

svm_hash_stdin() {
  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 | awk '{print $1}'
  elif command -v sha256sum >/dev/null 2>&1; then
    sha256sum | awk '{print $1}'
  else
    cksum | awk '{print $1}'
  fi
}

svm_cwd() {
  (cd "${1:-$PWD}" && pwd -P)
}

# Deterministic, human-readable machine name for a working directory.
svm_machine_name_for_cwd() {
  local cwd base hash
  cwd="$(svm_cwd "$1")"
  base="$(basename "$cwd" | tr '[:upper:]' '[:lower:]' | tr -cd 'a-z0-9-' | cut -c1-20)"
  [ -n "$base" ] || base="root"
  hash="$(printf '%s' "$cwd" | svm_hash_stdin | cut -c1-8)"
  printf '%s-%s-%s\n' "$SMOLVM_MACHINE_PREFIX" "$base" "$hash"
}

# Print the machine's state, or "missing" if it does not exist.
svm_machine_state() {
  local name="$1" out
  out="$(smolvm machine ls --json 2>/dev/null | python3 -c '
import json, sys
name = sys.argv[1]
for m in json.load(sys.stdin):
    if m.get("name") == name:
        print(m.get("state", "unknown"))
        break
' "$name" 2>/dev/null || true)"
  printf '%s\n' "${out:-missing}"
}

# Print a label value from a machine (empty if unset/missing).
svm_machine_label() {
  local name="$1" key="$2"
  smolvm machine ls --json 2>/dev/null | python3 -c '
import json, sys
name, key = sys.argv[1], sys.argv[2]
for m in json.load(sys.stdin):
    if m.get("name") == name:
        print((m.get("labels") or {}).get(key, ""))
        break
' "$name" "$key" 2>/dev/null || true
}

# Print names of all machines managed by this project, one per line.
svm_managed_machine_names() {
  smolvm machine ls --json 2>/dev/null | python3 -c '
import json, sys
for m in json.load(sys.stdin):
    labels = m.get("labels") or {}
    if str(labels.get("svm.managed", "")) == "1":
        print(m.get("name", ""))
'
}

# Populate SVM_CONFIG_MOUNT_SPECS with the HOST:GUEST[:ro] specs configured in
# mounts.conf (excluding the CWD).
# Missing rw host directories are created on the host so their state persists
# across VMs; ro directories (and rw directories that cannot be created) are
# skipped when absent.
svm_collect_config_mount_specs() {
  local cwd="${1:-}"
  SVM_CONFIG_MOUNT_SPECS=()

  [ -f "$SMOLVM_MOUNTS_FILE" ] || return 0

  local host guest mode host_exp guest_path spec
  while IFS='|' read -r host guest mode || [ -n "${host:-}" ]; do
    host="$(svm_trim "${host:-}")"
    case "$host" in ''|\#*) continue ;; esac

    guest="$(svm_trim "${guest:-}")"
    mode="$(svm_trim "${mode:-}")"

    case "$host" in
      '~') host_exp="$HOME" ;;
      '~/'*) host_exp="$HOME/${host#\~/}" ;;
      /*) host_exp="$host" ;;
      *) host_exp="$HOME/$host" ;;
    esac

    [ "$host_exp" != "$cwd" ] || continue

    if [ "$mode" = "ro" ]; then
      [ -d "$host_exp" ] || continue
    else
      mkdir -p "$host_exp" || {
        svm_info "warning: could not create mount directory '$host_exp'; skipping"
        continue
      }
    fi

    if [ -z "$guest" ]; then
      case "$host" in
        '~/'*) guest="${host#\~/}" ;;
        /*) guest="$host" ;;
        *) guest="$host" ;;
      esac
    fi

    case "$guest" in
      '~') guest_path="$SMOLVM_GUEST_HOME" ;;
      '~/'*) guest_path="$SMOLVM_GUEST_HOME/${guest#\~/}" ;;
      /*) guest_path="$guest" ;;
      *) guest_path="$SMOLVM_GUEST_HOME/$guest" ;;
    esac

    spec="$host_exp:$guest_path"
    [ "$mode" = "ro" ] && spec="$spec:ro"
    SVM_CONFIG_MOUNT_SPECS+=("$spec")
  done < "$SMOLVM_MOUNTS_FILE"
}

# Populate SVM_MOUNT_ARGS with -v flags: CWD (same path) + configured host dirs.
svm_collect_mount_args() {
  local cwd="$1"
  local spec
  SVM_MOUNT_ARGS=()
  SVM_MOUNT_ARGS+=(-v "$cwd:$cwd")
  svm_collect_config_mount_specs "$cwd"
  for spec in "${SVM_CONFIG_MOUNT_SPECS[@]+"${SVM_CONFIG_MOUNT_SPECS[@]}"}"; do
    SVM_MOUNT_ARGS+=(-v "$spec")
  done
}

# Fingerprint of a mount spec list (sorted, newline-joined). Stored in the
# svm.mounts_hash label so a stopped machine can be reconciled on next start.
svm_mount_specs_hash() {
  { for spec in "$@"; do printf '%s\n' "$spec"; done; } | LC_ALL=C sort | svm_hash_stdin | cut -c1-16
}

# Join a mount spec list with ";" for storage in the svm.mounts label.
svm_mount_specs_join() {
  local IFS=';'
  printf '%s' "$*"
}

# Reconcile the mounts on a stopped machine to the configured mount list.
# Usage: svm_update_machine_mounts <name> <old-joined> <new-joined> [old-recorded]
# <old-joined> holds the specs the machine is known to have (from its
# svm.mounts label); specs in it that are no longer configured are removed.
# <new-joined> specs not in <old-joined> are added. The optional fourth
# argument is "1" when the machine carries an svm.mounts label, 0 when it
# predates it: in that case a failed --remove-volume is ignored, because the
# machine may never have had that mount.
# `smolvm machine update -v` / --remove-volume take effect on the next start.
# Returns 0 if anything changed, 1 if the machine was already up to date,
# 2 if smolvm rejected an update.
svm_update_machine_mounts() {
  local name="$1" old_joined="$2" new_joined="$3" old_recorded="${4:-1}"
  local old_nl new_nl spec changed=0
  old_nl="$(printf '%s' "$old_joined" | tr ';' '\n')"
  new_nl="$(printf '%s' "$new_joined" | tr ';' '\n')"

  if [ -n "$old_nl" ]; then
    while IFS= read -r spec; do
      [ -n "$spec" ] || continue
      if ! printf '%s\n' "$new_nl" | grep -qxF -- "$spec"; then
        if ! smolvm machine update --name "$name" --remove-volume "$spec" >&2; then
          [ "$old_recorded" = "1" ] && return 2
          continue
        fi
        changed=1
      fi
    done <<< "$old_nl"
  fi

  if [ -n "$new_nl" ]; then
    while IFS= read -r spec; do
      [ -n "$spec" ] || continue
      if ! printf '%s\n' "$old_nl" | grep -qxF -- "$spec"; then
        smolvm machine update --name "$name" -v "$spec" >&2 || return 2
        changed=1
      fi
    done <<< "$new_nl"
  fi

  [ "$changed" = "1" ] && return 0
  return 1
}

# Read the svm.mounts label from a machine record (empty if unset).
svm_machine_mounts_label() {
  svm_machine_label "$1" svm.mounts
}

# Populate SVM_ENV_ARGS with --secret-env flags for host vars listed in env.list.
svm_collect_env_args() {
  SVM_ENV_ARGS=()
  [ -f "$SMOLVM_ENV_FILE" ] || return 0

  local var
  while IFS= read -r var || [ -n "$var" ]; do
    var="$(svm_trim "$var")"
    case "$var" in ''|\#*) continue ;; esac
    case "$var" in
      [A-Za-z_]*) ;;
      *) continue ;;
    esac
    case "$var" in
      *[!A-Za-z0-9_]*) continue ;;
    esac
    if eval "[ -n \"\${$var:-}\" ]"; then
      SVM_ENV_ARGS+=(--secret-env "$var=$var")
    fi
  done < "$SMOLVM_ENV_FILE"
}

# Ensure the machine for a directory exists and is running.
# Sets SVM_MACHINE_NAME on success.
svm_ensure_machine() {
  local cwd name state image created
  cwd="$(svm_cwd "${1:-$PWD}")"
  name="$(svm_machine_name_for_cwd "$cwd")"
  image="$(svm_image_path "$SMOLVM_IMAGE_NAME")"

  svm_require_smolvm
  svm_require_python

  # Refuse to mount a directory that contains the whole host home directory.
  local home_real
  home_real="$(cd "$HOME" 2>/dev/null && pwd -P || printf '%s' "$HOME")"
  case "$cwd" in
    "$home_real"/*) ;;
    *)
      case "$home_real" in
        "$cwd"|"$cwd"/*)
          if [ "${SMOLVM_ALLOW_HOME_MOUNT:-0}" != "1" ]; then
            svm_die "refusing to mount $cwd into a VM because it contains \$HOME ($home_real); cd into a project directory (or set SMOLVM_ALLOW_HOME_MOUNT=1)"
          fi
          ;;
      esac
      ;;
  esac

  state="$(svm_machine_state "$name")"
  created=0

  # Configured mount specs (excluding the CWD), plus their label and hash.
  svm_collect_config_mount_specs "$cwd"
  local mounts_label mounts_hash
  mounts_label="$(svm_mount_specs_join "${SVM_CONFIG_MOUNT_SPECS[@]+"${SVM_CONFIG_MOUNT_SPECS[@]}"}")"
  mounts_hash="$(svm_mount_specs_hash "${SVM_CONFIG_MOUNT_SPECS[@]+"${SVM_CONFIG_MOUNT_SPECS[@]}"}")"

  if [ "$state" = "missing" ]; then
    svm_require_image "$SMOLVM_IMAGE_NAME"
    svm_info "creating VM '$name' for $cwd"
    SVM_MOUNT_ARGS=(-v "$cwd:$cwd")
    local spec
    for spec in "${SVM_CONFIG_MOUNT_SPECS[@]+"${SVM_CONFIG_MOUNT_SPECS[@]}"}"; do
      SVM_MOUNT_ARGS+=(-v "$spec")
    done

    local -a net_args extra_args ssh_args
    net_args=()
    extra_args=()
    ssh_args=()
    if [ -n "$SMOLVM_NET_FLAGS" ]; then
      read -r -a net_args <<< "$SMOLVM_NET_FLAGS"
    fi
    if [ -n "$SMOLVM_EXTRA_FLAGS" ]; then
      read -r -a extra_args <<< "$SMOLVM_EXTRA_FLAGS"
    fi
    case "$SMOLVM_SSH_AGENT" in
      on) ssh_args=(--ssh-agent) ;;
      auto|1|true|yes)
        if [ -n "${SSH_AUTH_SOCK:-}" ]; then ssh_args=(--ssh-agent); fi
        ;;
      off|0|false|no) ;;
      *) svm_die "invalid SMOLVM_SSH_AGENT: $SMOLVM_SSH_AGENT (use auto, on, or off)" ;;
    esac

    smolvm machine create \
      --name "$name" \
      --from "$image" \
      --user "$SMOLVM_GUEST_USER" \
      --cpus "$SMOLVM_CPUS" \
      --mem "$SMOLVM_MEMORY" \
      --label svm.managed=1 \
      --label "svm.cwd=$cwd" \
      --label "svm.image=$SMOLVM_IMAGE_NAME" \
      --label "svm.mounts=$mounts_label" \
      --label "svm.mounts_hash=$mounts_hash" \
      "${net_args[@]+"${net_args[@]}"}" \
      "${ssh_args[@]+"${ssh_args[@]}"}" \
      "${extra_args[@]+"${extra_args[@]}"}" \
      "${SVM_MOUNT_ARGS[@]+"${SVM_MOUNT_ARGS[@]}"}" \
      -- sleep infinity >&2
    created=1
    state="stopped"
  else
    # An existing machine only reads mounts.conf at creation. Reconcile a
    # stopped machine so mounts changed since then take effect on this start.
    local current_hash current_label old_recorded rc
    current_hash="$(svm_machine_label "$name" svm.mounts_hash)"
    if [ "$current_hash" != "$mounts_hash" ]; then
      if [ "$state" = "running" ]; then
        svm_info "warning: mounts.conf changed since VM '$name' was created; stop it (svm stop) and relaunch to apply the new mounts"
      else
        current_label="$(svm_machine_mounts_label "$name")"
        if [ -n "$current_label" ]; then old_recorded=1; else old_recorded=0; fi
        svm_info "updating mounts for VM '$name'"
        rc=0
        svm_update_machine_mounts "$name" "$current_label" "$mounts_label" "$old_recorded" || rc=$?
        if [ "$rc" = "2" ]; then
          svm_die "failed to update mounts for VM '$name' (run 'svm reset' to recreate it)"
        fi
        smolvm machine update --name "$name" \
          --label "svm.mounts=$mounts_label" \
          --label "svm.mounts_hash=$mounts_hash" >&2
      fi
    fi
  fi

  if [ "$state" != "running" ]; then
    svm_info "starting VM '$name'"
    smolvm machine start --name "$name" >&2
  fi

  if [ "$created" = "1" ] && [ -f "$HOME/.gitconfig" ]; then
    if smolvm machine cp "$HOME/.gitconfig" "$name:$SMOLVM_GUEST_HOME/.gitconfig" >/dev/null 2>&1; then
      smolvm machine exec --name "$name" -- \
        chown "$SMOLVM_GUEST_USER:$SMOLVM_GUEST_USER" "$SMOLVM_GUEST_HOME/.gitconfig" >/dev/null 2>&1 || true
    fi
  fi

  SVM_MACHINE_NAME="$name"
}

# Run a command inside a named machine as the guest user.
# Usage: svm_exec_in_machine <machine-name> <workdir> <cmd...>
svm_exec_in_machine() {
  local name="$1" workdir="$2"
  shift 2

  svm_collect_env_args

  local -a args env_args tty_args
  args=(--name "$name")
  tty_args=(-i)
  if [ -t 0 ] && [ -t 1 ]; then
    tty_args=(-i -t)
  fi

  env_args=(-e "TERM=${TERM:-xterm-256color}")
  if [ -n "${COLORTERM:-}" ]; then
    env_args+=(-e "COLORTERM=$COLORTERM")
  fi

  # Carry the host's git identity into the VM.
  local git_name git_email
  git_name="${GIT_AUTHOR_NAME:-}"
  if [ -z "$git_name" ]; then
    git_name="$(git config --global user.name 2>/dev/null || true)"
  fi
  git_email="${GIT_AUTHOR_EMAIL:-}"
  if [ -z "$git_email" ]; then
    git_email="$(git config --global user.email 2>/dev/null || true)"
  fi
  if [ -n "$git_name" ]; then
    env_args+=(-e "GIT_AUTHOR_NAME=$git_name" -e "GIT_COMMITTER_NAME=$git_name")
  fi
  if [ -n "$git_email" ]; then
    env_args+=(-e "GIT_AUTHOR_EMAIL=$git_email" -e "GIT_COMMITTER_EMAIL=$git_email")
  fi

  if [ -n "$workdir" ]; then
    args+=(--workdir "$workdir")
  fi
  args+=(--user "$SMOLVM_GUEST_USER")

  smolvm machine exec "${args[@]}" "${tty_args[@]}" "${env_args[@]}" \
    "${SVM_ENV_ARGS[@]+"${SVM_ENV_ARGS[@]}"}" -- "$@"
}
