#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CLIENT_BIN="${SCRIPT_DIR}/build/complex_client"

if [[ ! -x "${CLIENT_BIN}" ]]; then
    echo "ERROR: ${CLIENT_BIN} not found. Run ${SCRIPT_DIR}/build.sh first." >&2
    exit 1
fi

if [[ $# -eq 0 ]]; then
    exec "${CLIENT_BIN}" "127.0.0.1" "19101"
elif [[ $# -eq 1 ]]; then
    exec "${CLIENT_BIN}" "$1"
else
    exec "${CLIENT_BIN}" "$1" "$2"
fi
