#!/usr/bin/env bash
# DEPRECATED_FILE: superseded by the Go rewrite (internal/). Kept only as rewrite reference; do not extend or execute.
# Build the agent VM image and publish it to ~/.smolvms/<name>.smolmachine.
#
# Usage: build/build-image.sh [image-name]
#
# Environment overrides:
#   SMOLVM_BASE_IMAGE   base OCI image (default: debian:12)
#   PI_VERSION          pi version (default: latest)
#   OPENCODE_VERSION    opencode version (default: latest)
#   OMP_VERSION         omp version (default: latest)
#   MAKI_VERSION        maki version (default: latest)
#   GH_VERSION          GitHub CLI version (default: latest)
#   NTN_VERSION         Notion CLI version (default: latest)
#   SMOLVM_BUILD_KEEP=1 keep the temporary build VM for debugging
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SMOLVM_HOME="$(cd "$SCRIPT_DIR/.." && pwd)"
# shellcheck source=../lib/common.sh
. "$SMOLVM_HOME/lib/common.sh"

svm_require_smolvm
svm_require_python

image_name="${1:-$SMOLVM_IMAGE_NAME}"
case "$image_name" in
  ''|*/*) svm_die "invalid image name: '$image_name'" ;;
esac

mkdir -p "$SMOLVM_IMAGE_DIR"
image_file="$(svm_image_path "$image_name")"
build_vm="svm-build-$$"
tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/svm-build.XXXXXX")"

cleanup() {
  if [ "${SMOLVM_BUILD_KEEP:-0}" = "1" ]; then
    svm_info "keeping build VM '$build_vm' (SMOLVM_BUILD_KEEP=1)"
  else
    smolvm machine stop --name "$build_vm" --force >/dev/null 2>&1 || true
    smolvm machine delete --name "$build_vm" -f >/dev/null 2>&1 || true
  fi
  rm -rf "$tmpdir"
}
trap cleanup EXIT

base_image="${SMOLVM_BASE_IMAGE:-debian:12}"

svm_info "creating build VM '$build_vm' from $base_image"
smolvm machine create \
  --name "$build_vm" \
  --image "$base_image" \
  --net \
  --cpus 4 \
  --mem 4096
smolvm machine start --name "$build_vm"

svm_info "copying provisioning script into build VM"
smolvm machine cp "$SCRIPT_DIR/provision.sh" "$build_vm:/tmp/provision.sh"

svm_info "provisioning dev tooling and agent harnesses (this takes a few minutes)"
exec_env=()
[ -n "${PI_VERSION:-}" ] && exec_env+=(-e "PI_VERSION=$PI_VERSION")
[ -n "${OPENCODE_VERSION:-}" ] && exec_env+=(-e "OPENCODE_VERSION=$OPENCODE_VERSION")
[ -n "${OMP_VERSION:-}" ] && exec_env+=(-e "OMP_VERSION=$OMP_VERSION")
[ -n "${MAKI_VERSION:-}" ] && exec_env+=(-e "MAKI_VERSION=$MAKI_VERSION")
[ -n "${GH_VERSION:-}" ] && exec_env+=(-e "GH_VERSION=$GH_VERSION")
[ -n "${NTN_VERSION:-}" ] && exec_env+=(-e "NTN_VERSION=$NTN_VERSION")
smolvm machine exec --name "$build_vm" \
  "${exec_env[@]+"${exec_env[@]}"}" -- bash /tmp/provision.sh

svm_info "stopping build VM"
smolvm machine stop --name "$build_vm"

svm_info "packing image from build VM"
smolvm pack create \
  --from-vm "$build_vm" \
  --no-sign \
  --cpus "$SMOLVM_CPUS" \
  --mem "$SMOLVM_MEMORY" \
  -o "$tmpdir/out"

[ -f "$tmpdir/out.smolmachine" ] || svm_die "packing failed: no .smolmachine produced"

# Publish atomically into the image directory (only the sidecar is needed;
# the stub binary pack-create emits is discarded).
cp "$tmpdir/out.smolmachine" "$image_file.tmp.$$"
mv "$image_file.tmp.$$" "$image_file"

svm_info "published image: $image_file ($(du -h "$image_file" | awk '{print $1}'))"
svm_info "use 'pi', 'oc', 'omp', or 'maki' to start an agent in a VM; run 'svm reset' in a directory to recreate its VM from this image"
