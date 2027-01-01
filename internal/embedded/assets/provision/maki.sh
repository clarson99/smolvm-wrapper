#!/usr/bin/env bash
# Runs inside the smolvm build VM (as root) to provision the agent dev image.
set -euo pipefail

echo "==> Installing maki"
resolve_maki_version() {
  local v
  v="$(curl -fsSL https://api.github.com/repos/tontinton/maki/releases/latest 2>/dev/null \
    | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v\{0,1\}\([^"]*\)".*/\1/p' \
    | head -n1 || true)"
  if [ -z "$v" ]; then
    v="$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
      https://github.com/tontinton/maki/releases/latest 2>/dev/null \
      | sed -n 's#.*/tag/v\{0,1\}##p' | head -n1 || true)"
  fi
  printf '%s\n' "$v"
}

maki_version="${MAKI_VERSION:-}"
if [ -z "$maki_version" ] || [ "$maki_version" = "latest" ]; then
  maki_version="$(resolve_maki_version)"
fi
[ -n "$maki_version" ] || { echo "could not determine latest maki version" >&2; exit 1; }
case "$(uname -m)" in
  aarch64|arm64) maki_arch="aarch64" ;;
  x86_64|amd64) maki_arch="x86_64" ;;
  *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac
maki_target="${maki_arch}-unknown-linux-musl"
maki_archive="maki-v${maki_version}-${maki_target}.tar.gz"
maki_url="https://github.com/tontinton/maki/releases/download/v${maki_version}/${maki_archive}"
echo "    maki v${maki_version} (${maki_target})"
curl -fsSL "$maki_url" -o "/tmp/${maki_archive}"
curl -fsSL "https://github.com/tontinton/maki/releases/download/v${maki_version}/sha256sums.txt" -o /tmp/maki.sha256sums.txt
if grep " ${maki_archive}\$" /tmp/maki.sha256sums.txt >/tmp/maki.sum; then
  (cd /tmp && sha256sum -c maki.sum)
fi
tar -xzf "/tmp/${maki_archive}" -C /tmp maki
install -m 0755 /tmp/maki /usr/local/bin/maki
rm -f "/tmp/${maki_archive}" /tmp/maki /tmp/maki.sum /tmp/maki.sha256sums.txt

