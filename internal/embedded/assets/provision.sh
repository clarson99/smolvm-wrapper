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

echo "==> Installing gh"
resolve_gh_version() {
  local v
  v="$(curl -fsSL https://api.github.com/repos/cli/cli/releases/latest 2>/dev/null \
    | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v\{0,1\}\([^"]*\)".*/\1/p' \
    | head -n1 || true)"
  if [ -z "$v" ]; then
    v="$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
      https://github.com/cli/cli/releases/latest 2>/dev/null \
      | sed -n 's#.*/tag/v\{0,1\}##p' | head -n1 || true)"
  fi
  printf '%s\n' "$v"
}

gh_version="${GH_VERSION:-}"
if [ -z "$gh_version" ] || [ "$gh_version" = "latest" ]; then
  gh_version="$(resolve_gh_version)"
fi
[ -n "$gh_version" ] || { echo "could not determine latest gh version" >&2; exit 1; }
case "$(uname -m)" in
  aarch64|arm64) gh_arch="arm64" ;;
  x86_64|amd64) gh_arch="amd64" ;;
  *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac
gh_archive="gh_${gh_version}_linux_${gh_arch}.tar.gz"
gh_url="https://github.com/cli/cli/releases/download/v${gh_version}/${gh_archive}"
echo "    gh v${gh_version} (linux_${gh_arch})"
curl -fsSL "$gh_url" -o "/tmp/${gh_archive}"
curl -fsSL "https://github.com/cli/cli/releases/download/v${gh_version}/gh_${gh_version}_checksums.txt" -o /tmp/gh.checksums.txt
if grep " ${gh_archive}\$" /tmp/gh.checksums.txt >/tmp/gh.sum; then
  (cd /tmp && sha256sum -c gh.sum)
fi
tar -xzf "/tmp/${gh_archive}" -C /tmp
install -m 0755 "/tmp/gh_${gh_version}_linux_${gh_arch}/bin/gh" /usr/local/bin/gh
rm -rf "/tmp/${gh_archive}" "/tmp/gh_${gh_version}_linux_${gh_arch}" /tmp/gh.sum /tmp/gh.checksums.txt

echo "==> Installing Notion CLI"
ntn_version="${NTN_VERSION:-}"
if [ -z "$ntn_version" ] || [ "$ntn_version" = "latest" ]; then
  ntn_version="$(curl -fsSL https://ntn.dev/latest.txt 2>/dev/null | tr -d '[:space:]' || true)"
fi
[ -n "$ntn_version" ] || { echo "could not determine latest Notion CLI version" >&2; exit 1; }
ntn_version="v${ntn_version#v}"
case "$(uname -m)" in
  aarch64|arm64) ntn_target="aarch64-unknown-linux-musl" ;;
  x86_64|amd64) ntn_target="x86_64-unknown-linux-musl" ;;
  *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac
ntn_archive="ntn-${ntn_target}.tar.gz"
ntn_url="https://ntn.dev/releases/${ntn_version}/${ntn_archive}"
echo "    ntn ${ntn_version} (${ntn_target})"
curl -fsSL "$ntn_url" -o "/tmp/${ntn_archive}"
curl -fsSL "${ntn_url}.sha256" -o /tmp/ntn.sha256
(cd /tmp && sha256sum -c /tmp/ntn.sha256)
tar -xzf "/tmp/${ntn_archive}" -C /tmp
install -m 0755 "/tmp/ntn-${ntn_target}/ntn" /usr/local/bin/ntn
rm -rf "/tmp/${ntn_archive}" "/tmp/ntn-${ntn_target}" /tmp/ntn.sha256

echo "==> Installing mise"
curl -fsSL https://mise.run | MISE_INSTALL_PATH=/usr/local/bin/mise sh

# System-wide toolchains so root (build) and dev (runtime) share one copy.
mkdir -p /etc/mise
cat > /etc/mise/config.toml <<'EOF'
[tools]
node = "lts"
go = "latest"
rust = "latest"
python = "latest"
task = "latest"
uv = "latest"
EOF

echo "==> Installing go, rust, python, nodejs, task, uv via mise"
mise install --system node@lts go@latest rust@latest python@latest task@latest uv@latest
mise reshim --system 2>/dev/null || true

# Expose the mise-managed tools to login shells and this build.
cat > /etc/profile.d/mise.sh <<'EOF'
export PATH="/usr/local/share/mise/shims:$PATH"
EOF
export PATH="/usr/local/share/mise/shims:$PATH"

echo "==> Configuring user"
# The guest account name/home come from the svm config (SVM_GUEST_USER /
# SVM_GUEST_HOME, passed by `svm build`); the account keeps uid/gid 1000 so
# host directory mounts are owned by the workload user regardless of platform.
guest_user="${SVM_GUEST_USER:-dev}"
guest_home="${SVM_GUEST_HOME:-/home/$guest_user}"
# Some base images (e.g. node) ship a uid/gid 1000 'node' user. Rename it to
# the configured user when present; otherwise create that user (uid 1000).
if id node >/dev/null 2>&1; then
  groupmod -n "$guest_user" node
  usermod -l "$guest_user" -d "$guest_home" -m node
elif ! id "$guest_user" >/dev/null 2>&1; then
  groupadd -g 1000 "$guest_user"
  useradd -m -u 1000 -g 1000 -s /bin/bash "$guest_user"
fi
usermod -s /bin/bash "$guest_user"
mkdir -p "$guest_home/.config"
chown -R "$guest_user:$guest_user" "$guest_home"

echo "$guest_user ALL=(ALL) NOPASSWD:ALL" > "/etc/sudoers.d/$guest_user"
chmod 0440 "/etc/sudoers.d/$guest_user"

if [ ! -f "$guest_home/.bashrc" ]; then
  cat > "$guest_home/.bashrc" <<'EOF'
export PATH="/usr/local/share/mise/shims:/usr/local/bin:$PATH"
EOF
  chown "$guest_user:$guest_user" "$guest_home/.bashrc"
fi

# Agent-friendly tooling conveniences.
ln -sf /usr/bin/fdfind /usr/local/bin/fd 2>/dev/null || true
ln -sf /usr/bin/batcat /usr/local/bin/bat 2>/dev/null || true
git config --system --add safe.directory '*'
git config --system init.defaultBranch main
# Let git push/pull over HTTPS through `gh` using the forwarded GitHub token.
git config --system --add credential.https://github.com.helper ''
git config --system --add credential.https://github.com.helper '!gh auth git-credential'

# Keep global npm packages (pi, opencode) on the default PATH rather than in
# the mise-managed per-version node install directory.
npm config set prefix /usr/local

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

echo "==> Installing smolvm"
# The full release bundle (wrapper, libkrun/libkrunfw libs, agent rootfs and
# disk templates) lives in /opt/smolvm; link the wrapper onto the PATH.
resolve_smolvm_version() {
  local v
  v="$(curl -fsSL https://api.github.com/repos/smol-machines/smolvm/releases/latest 2>/dev/null \
    | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v\{0,1\}\([^"]*\)".*/\1/p' \
    | head -n1 || true)"
  if [ -z "$v" ]; then
    v="$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
      https://github.com/smol-machines/smolvm/releases/latest 2>/dev/null \
      | sed -n 's#.*/tag/v\{0,1\}##p' | head -n1 || true)"
  fi
  printf '%s\n' "$v"
}

smolvm_version="${SMOLVM_VERSION:-}"
if [ -z "$smolvm_version" ] || [ "$smolvm_version" = "latest" ]; then
  smolvm_version="$(resolve_smolvm_version)"
fi
[ -n "$smolvm_version" ] || { echo "could not determine latest smolvm version" >&2; exit 1; }
case "$(uname -m)" in
  aarch64|arm64) smolvm_arch="arm64" ;;
  x86_64|amd64) smolvm_arch="x86_64" ;;
  *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac
smolvm_archive="smolvm-${smolvm_version}-linux-${smolvm_arch}.tar.gz"
smolvm_url="https://github.com/smol-machines/smolvm/releases/download/v${smolvm_version}/${smolvm_archive}"
echo "    smolvm v${smolvm_version} (${smolvm_archive})"
rm -rf /opt/smolvm /tmp/smolvm-install
mkdir -p /tmp/smolvm-install
curl -fsSL "$smolvm_url" -o "/tmp/smolvm-install/${smolvm_archive}"
curl -fsSL "https://github.com/smol-machines/smolvm/releases/download/v${smolvm_version}/checksums.sha256" -o /tmp/smolvm-install/checksums.sha256
if grep "  ${smolvm_archive}\$" /tmp/smolvm-install/checksums.sha256 >/tmp/smolvm-install/smolvm.sum; then
  (cd /tmp/smolvm-install && sha256sum -c smolvm.sum)
fi
tar --no-same-owner -xpzf "/tmp/smolvm-install/${smolvm_archive}" -C /tmp/smolvm-install
mv "/tmp/smolvm-install/smolvm-${smolvm_version}-linux-${smolvm_arch}" /opt/smolvm
echo "$smolvm_version" > /opt/smolvm/.version
chmod +x /opt/smolvm/smolvm /opt/smolvm/smolvm-bin
chmod -R a+rX /opt/smolvm
ln -sf /opt/smolvm/smolvm /usr/local/bin/smolvm
rm -rf /tmp/smolvm-install

# Symlink mise shims into /usr/local/bin so commands that inherit smolvm's
# default PATH (no login shell) still reach the version-managed tools.
for shim in /usr/local/share/mise/shims/*; do
  [ -e "$shim" ] || continue
  ln -sf "$shim" "/usr/local/bin/$(basename "$shim")"
done

echo "==> Cleaning up"
npm cache clean --force >/dev/null 2>&1 || true
rm -rf /root/.npm /var/lib/apt/lists/* /var/cache/apt/archives/*.deb

echo "==> Installed versions"
runuser -u "$guest_user" -- env HOME="$guest_home" pi --version || true
runuser -u "$guest_user" -- env HOME="$guest_home" opencode --version || true
runuser -u "$guest_user" -- env HOME="$guest_home" omp --version || true
runuser -u "$guest_user" -- env HOME="$guest_home" maki --version || true
runuser -u "$guest_user" -- env HOME="$guest_home" smolvm --version || true
cargo --version
gh --version
git --version
go version
node --version
ntn --version
npm --version
python3 --version
task --version
uv --version
