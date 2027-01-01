#!/usr/bin/env bash
# Runs inside the smolvm build VM (as root) to provision the agent dev image.
set -euo pipefail

echo "==> Installing opencode"
oc_spec="opencode-ai@${OPENCODE_VERSION:-latest}"
npm install -g --allow-scripts=opencode-ai "$oc_spec"
if command -v opencode >/dev/null 2>&1; then
  ln -sf "$(command -v opencode)" /usr/local/bin/oc
fi

