#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BUILD_DIR="${SCRIPT_DIR}/build"
SERVER_BIN="${BUILD_DIR}/complex_server"
LOG_DIR="${BUILD_DIR}/logs"
RUNTIME_CONF="${BUILD_DIR}/server.conf"

if [[ ! -x "${SERVER_BIN}" ]]; then
    echo "ERROR: ${SERVER_BIN} not found. Run ${SCRIPT_DIR}/build.sh first." >&2
    exit 1
fi

mkdir -p "${LOG_DIR}"
sed "s|__LOG_DIR__|${LOG_DIR}|g" "${SCRIPT_DIR}/server.conf" > "${RUNTIME_CONF}"

exec "${SERVER_BIN}" --config="${RUNTIME_CONF}"
