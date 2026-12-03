#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mise exec -- actionlint
mise exec -- ghalint run
mise exec -- zizmor --offline .github/workflows

# GitHub runs the locked verification action before pnpm check:all.
# Local hooks use the installed extension for the same online provenance check.
if [ "${GITHUB_ACTIONS:-}" != "true" ]; then
  gh actions-lock --verify
fi
