#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
if ! git config --local --get --fixed-value include.path ../.gitconfig-hooks >/dev/null; then
  git config --local --add include.path ../.gitconfig-hooks
fi
