#!/usr/bin/env bash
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

svm_cwd() {
  (cd "${1:-$PWD}" && pwd -P)
}

# The single shared VM name (one VM reused for every directory).
svm_machine_name() {
  printf '%s\n' "$SMOLVM_MACHINE_NAME"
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

# Populate SVM_MOUNT_ARGS with -v flags for the configured host dirs.
# The current working directory is mounted at runtime instead (machine mount add).
svm_collect_mount_args() {
  SVM_MOUNT_ARGS=()

  [ -f "$SMOLVM_MOUNTS_FILE" ] || return 0

  local line host guest mode host_exp guest_path spec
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

    [ -d "$host_exp" ] || continue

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
    SVM_MOUNT_ARGS+=(-v "$spec")
  done < "$SMOLVM_MOUNTS_FILE"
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

# Ensure the single shared VM exists and is running, with the working directory
# mounted at the same absolute path inside it. Sets SVM_MACHINE_NAME on success.
svm_ensure_machine() {
  local cwd name state image created
  cwd="$(svm_cwd "${1:-$PWD}")"
  name="$(svm_machine_name)"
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

  if [ "$state" = "missing" ]; then
    svm_require_image "$SMOLVM_IMAGE_NAME"
    svm_info "creating shared VM '$name'"
    svm_collect_mount_args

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
      --label svm.shared=1 \
      --label "svm.image=$SMOLVM_IMAGE_NAME" \
      "${net_args[@]+"${net_args[@]}"}" \
      "${ssh_args[@]+"${ssh_args[@]}"}" \
      "${extra_args[@]+"${extra_args[@]}"}" \
      "${SVM_MOUNT_ARGS[@]+"${SVM_MOUNT_ARGS[@]}"}" \
      -- sleep infinity >&2
    created=1
    state="stopped"
  fi

  if [ "$state" != "running" ]; then
    svm_info "starting shared VM '$name'"
    smolvm machine start --name "$name" >&2
  fi

  if [ "$created" = "1" ] && [ -f "$HOME/.gitconfig" ]; then
    if smolvm machine cp "$HOME/.gitconfig" "$name:$SMOLVM_GUEST_HOME/.gitconfig" >/dev/null 2>&1; then
      smolvm machine exec --name "$name" -- \
        chown "$SMOLVM_GUEST_USER:$SMOLVM_GUEST_USER" "$SMOLVM_GUEST_HOME/.gitconfig" >/dev/null 2>&1 || true
    fi
  fi

  svm_mount_cwd "$name" "$cwd"

  SVM_MACHINE_NAME="$name"
}

# Mount a directory into a running VM at the same absolute path, unless it is
# already mounted there (machine mount add refuses a duplicate).
svm_mount_cwd() {
  local name="$1" cwd="$2"
  if smolvm machine mount ls --name "$name" --json 2>/dev/null | python3 -c '
import json, sys
target = sys.argv[1]
try:
    mounts = json.load(sys.stdin)
except Exception:
    mounts = []
for m in mounts:
    if m.get("target") == target:
        sys.exit(0)
sys.exit(1)
' "$cwd"; then
    return 0
  fi
  smolvm machine mount add --name "$name" -v "$cwd:$cwd" >&2
}

# Detach a directory mounted with machine mount add (best-effort).
svm_unmount_cwd() {
  local name="$1" cwd="$2"
  smolvm machine mount rm --name "$name" --target "$cwd" >/dev/null 2>&1 || true
}

# Run a command in the shared VM with the working directory ($1) mounted for the
# duration of the command; it is unmounted again on every exit path.
# Usage: svm_shared_run <cwd> <cmd...>
svm_shared_run() {
  local cwd
  cwd="$(svm_cwd "$1")"
  shift
  svm_ensure_machine "$cwd"
  SVM_SHARED_NAME="$SVM_MACHINE_NAME"
  SVM_SHARED_CWD="$cwd"

  trap svm_shared_release EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  trap 'exit 129' HUP

  svm_exec_in_machine "$SVM_SHARED_NAME" "$cwd" "$@"
}

# EXIT/signal cleanup for svm_shared_run: detach the mounted directory.
svm_shared_release() {
  local ec=$?
  trap - EXIT INT TERM HUP
  if [ -n "${SVM_SHARED_NAME:-}" ] && [ -n "${SVM_SHARED_CWD:-}" ]; then
    svm_unmount_cwd "$SVM_SHARED_NAME" "$SVM_SHARED_CWD"
  fi
  SVM_SHARED_NAME=
  SVM_SHARED_CWD=
  exit "$ec"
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
