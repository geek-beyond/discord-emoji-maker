#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p src/vendor
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" src/vendor/go-wasm-exec.js
cp "$(tinygo env TINYGOROOT)/targets/wasm_exec.js" src/vendor/tinygo-wasm-exec.js
cd go-renderer
go mod download
GOOS=js GOARCH=wasm go build -o renderer.wasm .
tinygo build -target wasm -o renderer-tinygo.wasm .
