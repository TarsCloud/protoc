#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
TARSJAVA_DIR="${TARSJAVA_DIR:-/Users/huitaoyu/Desktop/TarsJava}"

if [ -x "/Library/Java/JavaVirtualMachines/microsoft-21.jdk/Contents/Home/bin/java" ]; then
    JAVA_BIN="/Library/Java/JavaVirtualMachines/microsoft-21.jdk/Contents/Home/bin/java"
else
    JAVA_BIN="$(command -v java)"
fi

TARSJAVA_CP="$TARSJAVA_DIR/core/build/libs/tars-core-2.0.0.jar:$TARSJAVA_DIR/tars-netty/build/libs/tars-netty-2.0.0.jar:$TARSJAVA_DIR/tars-common-api/build/libs/tars-common-api-2.0.0.jar:$TARSJAVA_DIR/examples/tars-native-server/build/install/tars-native-server/lib/*"

if [ ! -d "$SCRIPT_DIR/build/classes" ]; then
    echo "Classes not built yet. Run $SCRIPT_DIR/build.sh first." >&2
    exit 1
fi

if [ "$#" -eq 0 ]; then
    set -- 127.0.0.1 19104
fi

exec "$JAVA_BIN" \
    -cp "$TARSJAVA_CP:$SCRIPT_DIR/build/classes" \
    com.qq.tars.interop.complex.ComplexInteropServer "$@"
