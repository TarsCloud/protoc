# Shared by the matrix and standalone language builds. Requires Bash.
INTEROP_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WORKSPACE="$(cd "$INTEROP_ROOT/../../.." && pwd)"

resolve_compiler() {
    if [[ -n "${TARSC_EXECUTABLE:-}" && -n "${TARSC_BIN:-}" && ! "$TARSC_EXECUTABLE" -ef "$TARSC_BIN" ]]; then
        echo "Conflicting TARSC_EXECUTABLE and TARSC_BIN" >&2
        return 1
    fi
    TARSC_BIN="${TARSC_EXECUTABLE:-${TARSC_BIN:-}}"
    if [[ -z "$TARSC_BIN" ]]; then
        TARSC_BIN="$1"
        mkdir -p "$(dirname "$1")"
        (cd "$INTEROP_ROOT/../.." && GOWORK=off go build -o "$1" ./cmd/tarsc)
    fi
    if [[ ! -f "$TARSC_BIN" || ! -x "$TARSC_BIN" ]]; then
        echo "Invalid tarsc executable: $TARSC_BIN" >&2
        return 1
    fi
    if [[ "$TARSC_BIN" != /* ]]; then TARSC_BIN="$PWD/$TARSC_BIN"; fi
    export TARSC_BIN TARSC_EXECUTABLE="$TARSC_BIN"
}

resolve_cpp() {
    local src="${TARSCPP_DIR:-$WORKSPACE/cpp}"
    if [[ -n "${TARSCPP_INSTALL:-}" ]]; then
        TARS_INCLUDES=(-I"$TARSCPP_INSTALL/include")
        TARS_LIBDIR="$TARSCPP_INSTALL/lib"
    else
        TARS_INCLUDES=(-I"$src/util/include" -I"$src/servant")
        TARS_LIBDIR="$src/build/lib"
    fi
    if [[ ! -f "$TARS_LIBDIR/libtarsservant.a" || ! -f "$TARS_LIBDIR/libtarsutil.a" ]]; then
        echo "Missing TarsCpp libraries in $TARS_LIBDIR. Build TARSCPP_DIR or set TARSCPP_INSTALL." >&2
        return 1
    fi
}

resolve_java() {
    local lib="${TARSJAVA_DIR:-$WORKSPACE/java}/examples/tars-native-server/build/install/tars-native-server/lib"
    JAVA_BIN="${JAVA_HOME:+$JAVA_HOME/bin/}java"
    JAVAC_BIN="${JAVA_HOME:+$JAVA_HOME/bin/}javac"
    if [[ -z "${TARSJAVA_CP:-}" ]] && ! compgen -G "$lib/tars-core-*.jar" >/dev/null; then
        echo "Missing TarsJava jars in $lib. Run ./gradlew :examples:tars-native-server:installDist in TARSJAVA_DIR or set TARSJAVA_CP." >&2
        return 1
    fi
    TARSJAVA_CP="${TARSJAVA_CP:-$lib/*}"
}
