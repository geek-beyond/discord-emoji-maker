#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build
cd backend
install -m 644 "$(go env GOROOT)/lib/wasm/wasm_exec.js" ../build/wasm_exec.js
GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false -ldflags='-s -w' -o ../build/bot.wasm ./cmd/worker
