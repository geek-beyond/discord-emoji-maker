#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../backend"
unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then
  echo "$unformatted"
  exit 1
fi
go vet ./...
GOOS=js GOARCH=wasm go vet ./cmd/worker
