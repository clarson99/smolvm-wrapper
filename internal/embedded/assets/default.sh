#!/usr/bin/env bash
# Default profile provision script for svm.
# Runs inside the build VM (as root) after the base toolchain/agents install.
# Add extra packages/tools for the default profile here.
set -euo pipefail
# apt-get install -y --no-install-recommends <package>
# npm install -g <package>
