#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build/tools
GOBIN="$(pwd)/build/tools" go install golang.org/x/vuln/cmd/govulncheck@v1.10.0
cd backend
GOOS=js GOARCH=wasm ../build/tools/govulncheck -show verbose ./cmd/worker
