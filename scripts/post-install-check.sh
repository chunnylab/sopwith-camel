#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="$ROOT_DIR/sopwith-camel"

if [[ -x "$BIN" ]]; then
  exec "$BIN" audit --fix "$@"
fi

cd "$ROOT_DIR"
exec go run ./cmd/sopwith-camel audit --fix "$@"
