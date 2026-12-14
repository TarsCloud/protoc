#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"
TARSJAVA_DIR="${TARSJAVA_DIR:-/Users/huitaoyu/Desktop/TarsJava}"

if [ -x "/Library/Java/JavaVirtualMachines/microsoft-21.jdk/Contents/Home/bin/javac" ]; then
    JAVAC_BIN="/Library/Java/JavaVirtualMachines/microsoft-21.jdk/Contents/Home/bin/javac"
else
    JAVAC_BIN="$(command -v javac)"
fi

TARSJAVA_CP="$TARSJAVA_DIR/core/build/libs/tars-core-2.0.0.jar:$TARSJAVA_DIR/tars-netty/build/libs/tars-netty-2.0.0.jar:$TARSJAVA_DIR/tars-common-api/build/libs/tars-common-api-2.0.0.jar:$TARSJAVA_DIR/examples/tars-native-server/build/install/tars-native-server/lib/*"

mkdir -p "$SCRIPT_DIR/build"

if [ -n "${TARSC_BIN:-}" ]; then
    TARSC="$TARSC_BIN"
else
    TARSC="$SCRIPT_DIR/build/tarsc"
    (cd "$REPO_ROOT" && go build -o "$TARSC" ./cmd/tarsc)
fi

rm -rf "$SCRIPT_DIR/gen" "$SCRIPT_DIR/build/classes"
mkdir -p "$SCRIPT_DIR/gen" "$SCRIPT_DIR/build/classes"

"$TARSC" \
    -I "$REPO_ROOT/test/interop" \
    --java_out="package_prefix=com.qq.tars.interop.complex.:$SCRIPT_DIR/gen" \
    "$REPO_ROOT/test/interop/common.tars" \
    "$REPO_ROOT/test/interop/complex.tars"

SOURCES_FILE="$SCRIPT_DIR/build/sources.txt"
find "$SCRIPT_DIR/gen" "$SCRIPT_DIR/src" -name "*.java" | sort > "$SOURCES_FILE"

"$JAVAC_BIN" \
    -encoding UTF-8 \
    -cp "$TARSJAVA_CP" \
    -d "$SCRIPT_DIR/build/classes" \
    @"$SOURCES_FILE"

echo "Built Java interop classes into $SCRIPT_DIR/build/classes"
