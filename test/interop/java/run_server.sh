#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
source "$SCRIPT_DIR/../env.sh"
resolve_java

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
