#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN="$SCRIPT_DIR/target/debug/server"

if [[ ! -x "$BIN" ]]; then
    echo "[rust-server] Binary not found: $BIN (run build.sh first)" >&2
    exit 1
fi

if [[ $# -ge 2 ]]; then
    ADDR="${1}:${2}"
elif [[ $# -eq 1 ]]; then
    ADDR="$1"
else
    ADDR="127.0.0.1:19103"
fi

exec "$BIN" "$ADDR"
