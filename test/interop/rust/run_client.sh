#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN="$SCRIPT_DIR/target/debug/client"

if [[ ! -x "$BIN" ]]; then
    echo "[rust-client] Binary not found: $BIN (run build.sh first)" >&2
    exit 1
fi

if [[ $# -eq 1 && "$1" == *:* ]]; then
    exec "$BIN" "$1"
fi

HOST="${1:-127.0.0.1}"
PORT="${2:-19103}"

exec "$BIN" "$HOST" "$PORT"
