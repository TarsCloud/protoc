#!/usr/bin/env bash
# Run on the opt-in Java and Rust checkouts. P0 reference revisions stay pinned.
set -euo pipefail
root="$(cd "${1:-$(dirname "$0")/../../..}" && pwd)"
: "${TARSC_EXECUTABLE:?Resolve tarsc.lock and export the absolute compiler path first}"
[[ "$TARSC_EXECUTABLE" = /* && -x "$TARSC_EXECUTABLE" ]] || exit 1
[[ -f "$root/java/interop/kotlin/HelloSmoke.kt" && -f "$root/rust/examples/interop/compiler.rs" ]] ||
    { echo 'Expected Java and Rust checkouts with external compiler support' >&2; exit 1; }
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
# Do not let a prebuilt binary or the bundled Go sources mask a failed override.
(
    cd "$root/java"
    ./gradlew --offline --rerun-tasks :interop:compileJava \
        :examples:tars-native-client:compileJava :interop:checkKotlinRpc 2>&1 | tee "$work/java"
    grep -q '^KOTLIN_RPC_OK' "$work/java"
    core=core/src/main/resources
    "$TARSC_EXECUTABLE" -I "$core" -o "java:$work/core" "$core"/*.tars
    javac -encoding UTF-8 -cp 'examples/tars-native-server/build/install/tars-native-server/lib/*' \
        -d "$work/classes" "$work/core"/tars/*.java
    ./gradlew --offline :interop:generateTarsJava > "$work/repeat"
    grep -q ':interop:generateTarsJava UP-TO-DATE' "$work/repeat"
    if TARSC_EXECUTABLE="$work/missing" ./gradlew --offline :interop:generateTarsJava >"$work/bad" 2>&1; then
        echo 'Gradle accepted a missing override' >&2
        exit 1
    fi
    grep -q 'absolute executable tarsc path' "$work/bad"
)
(
    cd "$root/rust"
    if TARSC_EXECUTABLE="$work/missing" cargo build --locked --offline -p tars-interop >"$work/bad" 2>&1; then
        echo 'Cargo accepted a missing override' >&2
        exit 1
    fi
    grep -q 'absolute tarsc path' "$work/bad"
    cargo build --locked --offline -p tars-interop
    cargo build --locked --offline -p tars-interop -v >"$work/repeat" 2>&1
    grep -q 'Fresh tars-interop' "$work/repeat"
)
echo 'Java, Kotlin and Rust project checks passed'
