#!/usr/bin/env bash
# Runs inside the smolvm build VM (as root) to provision the agent dev image.
set -euo pipefail

echo "==> Installing omp"
resolve_omp_version() {
  local v
  v="$(curl -fsSL https://api.github.com/repos/can1357/oh-my-pi/releases/latest 2>/dev/null \
    | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v\{0,1\}\([^"]*\)".*/\1/p' \
    | head -n1 || true)"
  if [ -z "$v" ]; then
    v="$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
      https://github.com/can1357/oh-my-pi/releases/latest 2>/dev/null \
      | sed -n 's#.*/tag/v\{0,1\}##p' | head -n1 || true)"
  fi
  printf '%s\n' "$v"
}

omp_version="${OMP_VERSION:-}"
if [ -z "$omp_version" ] || [ "$omp_version" = "latest" ]; then
  omp_version="$(resolve_omp_version)"
fi
[ -n "$omp_version" ] || { echo "could not determine latest omp version" >&2; exit 1; }
case "$(uname -m)" in
  aarch64|arm64) omp_arch="arm64" ;;
  x86_64|amd64) omp_arch="x64" ;;
  *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac
omp_url="https://github.com/can1357/oh-my-pi/releases/download/v${omp_version}/omp-linux-${omp_arch}"
echo "    omp v${omp_version} (omp-linux-${omp_arch})"
omp_file="/tmp/omp-linux-${omp_arch}"
curl -fsSL "$omp_url" -o "$omp_file"
curl -fsSL "https://github.com/can1357/oh-my-pi/releases/download/v${omp_version}/SHA256SUMS.txt" -o /tmp/omp.SHA256SUMS.txt
if grep " omp-linux-${omp_arch}\$" /tmp/omp.SHA256SUMS.txt >/tmp/omp.sum; then
  (cd /tmp && sha256sum -c omp.sum)
fi
install -m 0755 "$omp_file" /usr/local/bin/omp
rm -f "$omp_file" /tmp/omp.sum /tmp/omp.SHA256SUMS.txt
