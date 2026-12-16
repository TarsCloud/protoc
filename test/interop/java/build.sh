#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"
source "$SCRIPT_DIR/../env.sh"
resolve_compiler "$SCRIPT_DIR/build/tarsc"
TARSC="$TARSC_BIN"

resolve_java
rm -rf "$SCRIPT_DIR/gen" "$SCRIPT_DIR/build/classes"
mkdir -p "$SCRIPT_DIR/gen" "$SCRIPT_DIR/build/classes"

output=(--java_out="package_prefix=com.qq.tars.interop.complex.:$SCRIPT_DIR/gen")
if [[ ${1:-} == --legacy ]]; then output=(-o "java:$SCRIPT_DIR/gen" --java-package-prefix=com.qq.tars.interop.complex.); fi
"$TARSC" \
    -I "$REPO_ROOT/test/interop" \
    "${output[@]}" \
    "$REPO_ROOT/test/interop/common.tars" \
    "$REPO_ROOT/test/interop/complex.tars"

SOURCES_FILE="$SCRIPT_DIR/build/sources.txt"
find "$SCRIPT_DIR/gen" "$SCRIPT_DIR/src" -name "*.java" | sort | sed 's/^/"/;s/$/"/' > "$SOURCES_FILE"

"$JAVAC_BIN" \
    -encoding UTF-8 \
    -cp "$TARSJAVA_CP" \
    -d "$SCRIPT_DIR/build/classes" \
    @"$SOURCES_FILE"

echo "Built Java interop classes into $SCRIPT_DIR/build/classes"
