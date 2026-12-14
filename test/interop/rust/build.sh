#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INTEROP_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
REPO_ROOT="$(cd "$INTEROP_DIR/../.." && pwd)"

mkdir -p "$SCRIPT_DIR/target"

if [[ -n "${TARSC_BIN:-}" && -x "${TARSC_BIN}" ]]; then
    TARSC="$TARSC_BIN"
else
    TARSC="$SCRIPT_DIR/target/tarsc"
    echo "[rust-build] Building tarsc -> $TARSC"
    (cd "$REPO_ROOT" && go build -o "$TARSC" ./cmd/tarsc)
fi

GEN_DIR="$SCRIPT_DIR/src/gen"
rm -rf "$GEN_DIR"
mkdir -p "$GEN_DIR"

echo "[rust-build] Generating Rust code into $GEN_DIR"
"$TARSC" -I "$INTEROP_DIR" --rust_out="$GEN_DIR" \
    "$INTEROP_DIR/common.tars" \
    "$INTEROP_DIR/complex.tars"

if [[ ! -f "$SCRIPT_DIR/Cargo.lock" && -f "/Users/huitaoyu/Desktop/TarsRust/Cargo.lock" ]]; then
    cp /Users/huitaoyu/Desktop/TarsRust/Cargo.lock "$SCRIPT_DIR/Cargo.lock"
fi

echo "[rust-build] Building Rust server & client (offline)"
cargo build --offline \
    --manifest-path "$SCRIPT_DIR/Cargo.toml" \
    --target-dir "$SCRIPT_DIR/target"

echo "[rust-build] Done: $SCRIPT_DIR/target/debug/{server,client}"
