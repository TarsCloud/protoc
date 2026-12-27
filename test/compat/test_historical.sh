#!/usr/bin/env bash
# Compile actual call sites, not only generated sources. All requested tools
# are mandatory so a missing dependency cannot silently turn CI green.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
source "$here/../interop/env.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
resolve_compiler "$tmp/tarsc"
cp "$here/p6/Sample.tars" "$here/historical/"*.* "$tmp/"
cd "$tmp"
if [[ $# -eq 0 ]]; then set -- node python php android csharp rust; fi
for lang in "$@"; do
    case "$lang" in
    node)
        ln -s "${NODE_TEST_ROOT:?set NODE_TEST_ROOT to absolute npm prefix}/node_modules" node_modules
        for mode in ts dts; do
            "$TARSC_BIN" --compat=tars2node --client "--$mode" --dir="$mode" Sample.tars
        done
        echo 'module Demo { struct Flags { 0 require bool enabled; 1 optional bool active; 2 optional bool yes = true; 3 optional bool no = false; }; };' >Flags.tars
        for mode in js ts; do
            opts=(--compat=tars2node)
            if [[ $mode == ts ]]; then opts+=(--ts); fi
            "$TARSC_BIN" "${opts[@]}" --dir="$mode-old" Flags.tars
            "$TARSC_BIN" "${opts[@]}" --bool-default=false --dir="$mode-new" Flags.tars
        done
        mv consumer.ts ts/
        mv caller.ts dts/
        "$TARSC_BIN" --compat=tars2node --ts --server --long-type=bigint --dir=regular Json.tars
        "$TARSC_BIN" --compat=tars2node --server --optimize=s --long-type=bigint --dir=small Json.tars
        "$TARSC_BIN" --compat=tars2node --server --string-binary-encoding --long-type=bigint --dir=raw Json.tars
        node_modules/.bin/tsc --strict --skipLibCheck --target es2020 --module commonjs \
            ts/consumer.ts dts/caller.ts regular/Json.ts ts-{old,new}/FlagsTars.ts
        node ts/consumer.js
        node server.js
        node flags.js
        ;;
    python)
        "$TARSC_BIN" --compat=tars2python --runtime=legacy Sample.tars
        python3 -B consumer.py
        ;;
    php)
        "$TARSC_BIN" --compat=tars2php --runtime=protocol Sample.tars
        php consumer.php
        "$TARSC_BIN" --compat=tars2php --tup --dir=tup Sample.tars
        "$TARSC_BIN" --compat=tars2php --wup --dir=legacy Sample.tars
        cmp tup/Sample_wup.php legacy/Sample_wup.php
        # Exercise the historical include path, scalar wrappers and clone API.
        echo '<?php class c_struct {} class c_int {} class c_string {}' >tup/tars.php
        (cd tup && php -r '
            require "Sample_wup.php";
            $msg = new Msg();
            $copy = clone $msg;
            if ($msg->get_class_name() !== "Demo.Msg" || $msg->id === $copy->id) exit(1);
        ')
        ;;
    android)
        if [[ -n ${ANDROID_CODEC_JAR:-} ]]; then
            "$TARSC_BIN" --compat=tars2android Sample.tars Keyed.tars
            cp_android="$ANDROID_CODEC_JAR"
        else
            # The pinned pre-codec Java runtime exposes the same stream API.
            "$TARSC_BIN" --android_out=runtime=tarsjava:. Sample.tars Keyed.tars
            cp_android="$WORKSPACE/java/examples/tars-native-server/build/install/tars-native-server/lib/*"
        fi
        javac -proc:none -cp "$cp_android" Caller.java prx/Demo/*.java
        java -cp ".:$cp_android" Caller
        ;;
    csharp)
        "$TARSC_BIN" --compat=tars2cs --runtime=wup One.tars Two.tars
        cp Com/QQ/Split/Split_const.cs first.txt
        "$TARSC_BIN" --compat=tars2cs --runtime=wup Two.tars One.tars
        cmp first.txt Com/QQ/Split/Split_const.cs
        echo '<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net8.0</TargetFramework></PropertyGroup></Project>' >Caller.csproj
        dotnet run --project Caller.csproj
        # Compile the same caller against the current TUP namespace and layout.
        "$TARSC_BIN" --compat=tars2cs --runtime=tup --dir=modern One.tars Two.tars
        test -s modern/Com/QQ/Split/One_const.cs
        test -s modern/Com/QQ/Split/Two_const.cs
        cp Caller.cs Caller.csproj modern/
        dotnet run --project modern/Caller.csproj -p:DefineConstants=TUP_SDK
        echo 'module Split { const int CodeA = 2; };' >Conflict.tars
        if "$TARSC_BIN" --compat=tars2cs --runtime=wup --dir=conflict One.tars Conflict.tars >error.log 2>&1; then
            echo "unexpected success with duplicate module constant" >&2
            exit 1
        fi
        grep -q CodeA error.log
        ;;
    rust)
        "$TARSC_BIN" --rust_out=enum_default=first:. One.tars
        mkdir src
        mv One.rs src/model.rs
        sed "s|../../../../rust/|$WORKSPACE/rust/|g" "$here/../interop/rust/Cargo.toml" > Cargo.toml
        cp "$here/../interop/rust/Cargo.lock" .
        cat >src/main.rs <<'RS'
mod model;
use tars_core::codec::{Reader,TarsStruct};
fn main() {
    assert_eq!(model::split::A::default().state.0, 7);
    assert_eq!(model::split::A::read_from(&mut Reader::new(&[])).unwrap().state.0, 7);
    assert_eq!(model::split::A::read_from(&mut Reader::new(&[0, 99])).unwrap().state.0, 99);
    assert_eq!(model::split::A::read_from(&mut Reader::new(&[12])).unwrap().state.0, 0);
}
RS
        cargo run --locked --quiet
        ;;
    *) echo "unknown consumer: $lang" >&2; exit 1 ;;
    esac
    echo "$lang historical consumer passed"
done
