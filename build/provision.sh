#!/usr/bin/env bash
# Runs inside the smolvm build VM (as root) to provision the agent dev image.
# Invoked by build/build-image.sh. Do not run on the host.
set -euo pipefail

export DEBIAN_FRONTEND=noninteractive

echo "==> Installing common developer tooling"
apt-get update
apt-get install -y --no-install-recommends \
  bash-completion \
  bat \
  build-essential \
  ca-certificates \
  curl \
  dnsutils \
  fd-find \
  file \
  fzf \
  git \
  git-lfs \
  gnupg \
  iproute2 \
  jq \
  less \
  libffi-dev \
  libssl-dev \
  libsqlite3-dev \
  locales \
  nano \
  netcat-openbsd \
  openssh-client \
  pkg-config \
  procps \
  psmisc \
  python3 \
  python3-pip \
  python3-venv \
  ripgrep \
  sudo \
  tmux \
  tree \
  unzip \
  vim \
  wget \
  xz-utils \
  zip \
  zlib1g-dev

# gh is in newer Debian releases; install it when available.
if apt-cache show gh >/dev/null 2>&1; then
  apt-get install -y --no-install-recommends gh || true
fi

echo "==> Configuring user"
# The official node image ships a uid/gid 1000 'node' user. Rename it to 'dev'
# so host directory mounts can be owned by the workload user (uid 1000).
if id node >/dev/null 2>&1; then
  groupmod -n dev node
  usermod -l dev -d /home/dev -m node
elif ! id dev >/dev/null 2>&1; then
  groupadd -g 1000 dev
  useradd -m -u 1000 -g 1000 -s /bin/bash dev
fi
usermod -s /bin/bash dev
mkdir -p /home/dev/.config
chown -R dev:dev /home/dev

echo 'dev ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/dev
chmod 0440 /etc/sudoers.d/dev

if [ ! -f /home/dev/.bashrc ]; then
  cat > /home/dev/.bashrc <<'EOF'
export PATH="/usr/local/bin:$PATH"
EOF
  chown dev:dev /home/dev/.bashrc
fi

# Agent-friendly tooling conveniences.
ln -sf /usr/bin/fdfind /usr/local/bin/fd 2>/dev/null || true
ln -sf /usr/bin/batcat /usr/local/bin/bat 2>/dev/null || true
git config --system --add safe.directory '*'
git config --system init.defaultBranch main

echo "==> Installing pi"
pi_spec="@earendil-works/pi-coding-agent@${PI_VERSION:-latest}"
# npm 11+ only runs lifecycle scripts for packages explicitly allowed here.
npm install -g --allow-scripts=protobufjs "$pi_spec"

echo "==> Installing opencode"
oc_spec="opencode-ai@${OPENCODE_VERSION:-latest}"
npm install -g --allow-scripts=opencode-ai "$oc_spec"
if command -v opencode >/dev/null 2>&1; then
  ln -sf "$(command -v opencode)" /usr/local/bin/oc
fi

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

echo "==> Cleaning up"
npm cache clean --force >/dev/null 2>&1 || true
rm -rf /root/.npm /var/lib/apt/lists/* /var/cache/apt/archives/*.deb

echo "==> Installed versions"
runuser -u dev -- env HOME=/home/dev pi --version || true
runuser -u dev -- env HOME=/home/dev opencode --version || true
runuser -u dev -- env HOME=/home/dev omp --version || true
node --version && npm --version && python3 --version && git --version
