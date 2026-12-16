#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INTEROP_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

mkdir -p "$SCRIPT_DIR/target"

source "$SCRIPT_DIR/../env.sh"
resolve_compiler "$SCRIPT_DIR/target/tarsc"
TARSC="$TARSC_BIN"

GEN_DIR="$SCRIPT_DIR/src/gen"
rm -rf "$GEN_DIR"
mkdir -p "$GEN_DIR"

echo "[rust-build] Generating Rust code into $GEN_DIR"
output=(--rust_out="$GEN_DIR")
if [[ ${1:-} == --legacy ]]; then output=(-o "rust:$GEN_DIR"); fi
"$TARSC" -I "$INTEROP_DIR" "${output[@]}" \
    "$INTEROP_DIR/common.tars" \
    "$INTEROP_DIR/complex.tars"

echo "[rust-build] Building Rust server & client (locked)"
set --
if [[ ${RPC_PUSH:-0} == 1 ]]; then set -- --features push; fi
cargo build --locked "$@" \
    --manifest-path "$SCRIPT_DIR/Cargo.toml" \
    --target-dir "$SCRIPT_DIR/target"

echo "[rust-build] Done: $SCRIPT_DIR/target/debug/{server,client}"
