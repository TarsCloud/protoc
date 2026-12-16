#!/usr/bin/env bash
# No runtimes or network needed.
set -euo pipefail
source "$(dirname "$0")/../interop/env.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
unset TARSC_EXECUTABLE TARSC_BIN TARSJAVA_CP
mkdir 'with spaces'
cp /usr/bin/true 'with spaces/compiler'
cp /usr/bin/true other
fail() { echo "FAIL: $*" >&2; exit 1; }
if (export TARSC_EXECUTABLE=missing; resolve_compiler fallback); then fail missing; fi
if (export TARSC_EXECUTABLE=other TARSC_BIN='with spaces/compiler'; resolve_compiler fallback); then fail conflict; fi
if (export TARSJAVA_DIR="$tmp"; resolve_java); then fail jars; fi
if (export TARSCPP_INSTALL="$tmp"; resolve_cpp); then fail libs; fi
TARSC_BIN='with spaces/compiler'
resolve_compiler fallback
[[ "$TARSC_BIN" == "$PWD/with spaces/compiler" && "$TARSC_EXECUTABLE" == "$TARSC_BIN" ]] || fail relative
[[ ! -e fallback ]] || fail 'rebuilt explicit compiler'
echo 'Compiler selection and missing dependency tests passed.'
