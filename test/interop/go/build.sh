#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"

mkdir -p "$SCRIPT_DIR/build"

if [[ -n "${TARSC_BIN:-}" ]]; then
    if [[ "$TARSC_BIN" = /* ]]; then
        TARSC="$TARSC_BIN"
    else
        TARSC="$(pwd)/$TARSC_BIN"
    fi
else
    TARSC="$SCRIPT_DIR/build/tarsc"
    echo "[go-build] Building tarsc -> $TARSC"
    (cd "$REPO_ROOT" && GOWORK=off go build -o "$TARSC" ./cmd/tarsc)
fi

echo "[go-build] Generating Go code via tarsc..."
rm -rf "$SCRIPT_DIR/gen"
mkdir -p "$SCRIPT_DIR/gen"
(
    cd "$REPO_ROOT"
    "$TARSC" -I test/interop \
        --go_out=module=tars-interop-go/gen:test/interop/go/gen \
        test/interop/common.tars test/interop/complex.tars
)

echo "[go-build] Building complex_server and complex_client..."
(
    cd "$SCRIPT_DIR"
    GOWORK=off go build -o "$SCRIPT_DIR/build/complex_server" ./cmd/server
    GOWORK=off go build -o "$SCRIPT_DIR/build/complex_client" ./cmd/client
)

echo "[go-build] Build complete:"
echo "  server: $SCRIPT_DIR/build/complex_server"
echo "  client: $SCRIPT_DIR/build/complex_client"
