#!/usr/bin/env bash
# Runs inside the smolvm build VM (as root) to provision the agent dev image.
set -euo pipefail

echo "==> Installing pi"
pi_spec="@earendil-works/pi-coding-agent@${PI_VERSION:-latest}"
# npm 11+ only runs lifecycle scripts for packages explicitly allowed here.
npm install -g --allow-scripts=protobufjs "$pi_spec"

