#!/usr/bin/env bash
# Exercise generated call sites and exact wire representations on the pinned SDKs.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
source "$here/../interop/env.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
resolve_compiler "$tmp/tarsc"
cd "$tmp"
cp "$here/p6/Sample.tars" .
if [[ $# -eq 0 ]]; then set -- java kotlin go c; fi
for lang in "$@"; do
    case "$lang" in
    java)
        resolve_java
        for compact in true false; do
            dest="wire-$compact"
            "$TARSC_BIN" --compat=tars2java --check-default="$compact" --dir="$dest" Sample.tars
            "$TARSC_BIN" --android_out="runtime=tarsjava,check-default=$compact:$dest" Sample.tars
            "$JAVAC_BIN" -proc:none -cp "$TARSJAVA_CP" -d "$dest" "$dest"/demo/*.java "$dest"/prx/Demo/*.java "$here/historical/Wire.java"
            "$JAVA_BIN" -cp "$dest:$TARSJAVA_CP" Wire "$compact"
        done
        ;;
    kotlin)
        resolve_java
        "$TARSC_BIN" --kotlin_out=kt Sample.tars
        # Use the compiler already downloaded by the TarsJava Gradle wrapper.
        libs=("${TARSJAVA_DIR:-$WORKSPACE/java}"/examples/tars-native-server/build/install/tars-native-server/lib/tars-*.jar)
        if [[ -n ${KOTLIN_COMPILER_LIB:-} ]]; then
            klib="$KOTLIN_COMPILER_LIB"
        else
            gradle=$(sed -n 's|^distributionUrl=.*/\(gradle-.*\)-bin.zip$|\1|p' "${TARSJAVA_DIR:-$WORKSPACE/java}/gradle/wrapper/gradle-wrapper.properties")
            paths=("${GRADLE_USER_HOME:-$HOME/.gradle}"/wrapper/dists/"$gradle-bin"/*/"$gradle"/lib)
            klib="${paths[0]}"
        fi
        # Only compile against TarsJava APIs. HTTP dependencies may use newer Kotlin metadata.
        cpkt=""
        for jar in "${libs[@]}"; do
            cpkt="$cpkt$jar:"
        done
        stdlib=("$klib"/kotlin-stdlib-*.jar)
        cpkt="$cpkt${stdlib[0]}"
        "${KOTLIN_JAVA:-$JAVA_BIN}" -cp "$klib/*" org.jetbrains.kotlin.cli.jvm.K2JVMCompiler -no-stdlib -no-reflect \
            -classpath "$cpkt" -d classes kt/demo/*.kt "$here/historical/KotlinCaller.kt"
        "$JAVA_BIN" -cp "classes:$cpkt:$TARSJAVA_CP" KotlinCallerKt
        ;;
    go)
        "$TARSC_BIN" --compat=tars2go -outdir=generated Sample.tars
        cp "$here/historical/reuse_test.go.txt" generated/Demo/reuse_test.go
        (
            cd generated/Demo
            export GOWORK=off
            go mod init example.com/reuse
            go mod edit -require=github.com/TarsCloud/TarsGo@v0.0.0 -replace="github.com/TarsCloud/TarsGo=${TARSGO_DIR:-$WORKSPACE/go}"
            go test -mod=mod .
        )
        ;;
    c)
        echo 'module Alpha { enum State { Ready = 7 }; struct Item { 0 optional State state = Ready; }; };' >Alpha.tars
        echo 'module Beta { enum State { Ready = 9 }; struct Item { 0 optional State state = Ready; }; };' >Beta.tars
        runtime="$WORKSPACE/tup/tup-c"
        for prefix in false true; do
            "$TARSC_BIN" --c_out="enum_prefix=$prefix:$prefix" Alpha.tars Beta.tars
            flags=(-I"$runtime" -I"$prefix")
            if [[ $prefix == true ]]; then flags+=(-DPREFIX); fi
            for order in NORMAL REVERSE; do
                "${CC:-cc}" "${flags[@]}" -D"$order" "$prefix"/*.c "$here/historical/enums.c" "$runtime/Tars_c.c" -o enums
                ./enums
            done
        done
        ;;
    *) echo "unknown P2 test: $lang" >&2; exit 1 ;;
    esac
    echo "$lang compatibility checks passed"
done
