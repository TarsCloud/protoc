#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../../.." && pwd)
: "${TARSC_EXECUTABLE:?Set the absolute path to tarsc}"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
cp "$here"/{Sample,Defaults,More,Codec}.tars .
compile_cs() {
    if [[ -n ${CSC_EXE:-} ]]; then
        mono "$CSC_EXE" -nologo "$@"
    else
        csc -nologo "$@"
    fi
}
tup=$root/tup
check_c() {
    cc -I"$tup/tup-c" -Itars2c tars2c/Sample.c "$tup/tup-c/Tars_c.c" "$here/legacy.c" -o legacy
    ./legacy > legacy.log
}
mode=${1:-all}
case "$mode" in all|apple|cs|cs-tup|legacy) ;; *) exit 2 ;; esac
if [[ $mode == all || $mode == apple ]]; then
    "$TARSC_EXECUTABLE" --swift_out=models_only:swift --objc_out=models_only:objc Sample.tars
    swiftc swift/Demo/*.swift "$here/main.swift" -o swift-demo
    ./swift-demo
    clang -fobjc-arc -framework Foundation -Iobjc objc/*.m "$here/main.m" -o objc-demo
    ./objc-demo
    "$TARSC_EXECUTABLE" --objc_out=models_only:models --swift_out=models_only:models "$here/../../example.tars"
    clang -fobjc-arc -fsyntax-only models/*.m
    swiftc -typecheck models/Test/*.swift
fi
if [[ $mode == all || $mode == cs || $mode == cs-tup ]]; then
    "$TARSC_EXECUTABLE" --csharp_out=cs Sample.tars
    compile_cs -out:demo.exe cs/Demo/*.cs "$here/Program.cs"
    mono demo.exe
    "$TARSC_EXECUTABLE" --csharp_out=cs "$here/../../example.tars"
    compile_cs -target:library -out:example.dll cs/Test/*.cs
fi
if [[ $mode == cs-tup ]]; then
    "$TARSC_EXECUTABLE" --compat=tars2c --dir=tars2c Sample.tars
    "$TARSC_EXECUTABLE" --compat=tars2cs --dir=tars2cs Sample.tars Defaults.tars More.tars Codec.tars
    check_c
fi
if [[ $mode == all || $mode == legacy ]]; then
    bin=${LEGACY_BIN:-$root/cpp/build/bin}
    "$bin/tars2case" --dir="$work/tars2case" Sample.tars
    for tool in tars2c tars2oc tars2cs; do
        mkdir "$tool"
        "$TARSC_EXECUTABLE" --compat="$tool" --dir="$work/$tool" Sample.tars
    done
    "$TARSC_EXECUTABLE" --compat=tars2android --dir=tars2android Sample.tars
    for tool in tars2cs tars2oc tars2android; do
        "$TARSC_EXECUTABLE" --compat="$tool" --dir="$work/$tool" Defaults.tars More.tars Codec.tars
    done
    test -s tars2android/prx/Demo/Msg.java
    test ! -e tars2android/prx/Demo/EchoAgent.java
    test -s tars2oc/DemoMsg.h
    test -s tars2cs/Com/QQ/Demo/Msg.cs
    test -s tars2case/echo.case
    grep -Fq Tup.Tars tars2cs/Com/QQ/Demo/Msg.cs
    grep -q TarsObjectV2 tars2oc/DemoMsg.h
    grep -q writeTo tars2android/prx/Demo/Msg.java
    grep -q readFrom tars2android/prx/Demo/Msg.java
    "$TARSC_EXECUTABLE" --compat=tars2cs --with-servant --base-package=Legacy. --dir="$work/custom-cs" Sample.tars
    test -s custom-cs/Legacy/Demo/Msg.cs
    "$TARSC_EXECUTABLE" --compat=tars2oc --arc --with-namespace=ZZ --dir="$work/custom-oc" Sample.tars
    test -s custom-oc/ZZMsg.h
    "$TARSC_EXECUTABLE" --compat=tars2php --dir="$work/php" Sample.tars
    grep -Fq 'class Msg extends \TARS_Struct' php/Demo/Sample.php
    "$bin/tars2case" --json --dir="$work/tars2case" Sample.tars
    "$bin/tars2case" --web --dir="$work/tars2case" Sample.tars
    python3 -c 'import json; assert json.load(open("tars2case/Echo.json"))["echo"]["rettype"]=="int"'
    printf '#include "Sample.tars"\nmodule Extra { struct Box { 0 require Demo::Msg msg; }; };\n' > Box.tars
    "$bin/tarsmerge" --out=merged.tars Box.tars
    grep -q 'struct Msg' merged.tars
    grep -q 'struct Box' merged.tars
    if grep -q '^#include' merged.tars; then exit 1; fi
    check_c
    if [[ $(uname -s) == Darwin ]]; then
        headers="$tup/tup-oc/tup/tup/Serializable"
        mkdir objc-headers
        if [[ -f "$headers/TarsObjectV2.h" ]]; then
            sources=("$headers"/Tars*.m)
        else
            # The pinned historical checkout still stores these under Jce*.
            sources=("$headers"/Jce*.m)
            for header in "$headers"/Jce*.h; do
                ln -s "$header" "objc-headers/Tars${header##*Jce}"
            done
        fi
        clang -fsyntax-only -fobjc-arc -Iobjc-headers -I"$headers" custom-oc/*.m
        clang -Iobjc-headers -I"$headers" -Itars2oc -framework Foundation "${sources[@]}" tars2oc/*.m "$here/V2.m" -o v2
        ./v2
        cmp v2.bin c.bin
    fi
    if [[ -n ${ANDROID_TEST_CP:-} ]]; then
        # Test the generated codec bodies with TarsJava's streams. The original
        # Android TUP runtime is not bundled in this workspace.
        mkdir adapted
        for file in tars2android/prx/{Demo,Config,Codec}/*.java; do
            sed -e 's/com[.]tars[.]tup[.]tars[.]TarsStruct/com.qq.tars.protocol.tars.TarsStructBase/g' \
                -e 's/com[.]tars[.]tup[.]tars[.]TarsDisplayer/com.qq.tars.protocol.util.TarsDisplayer/g' \
                -e 's/com[.]tars[.]tup[.]tars[.]/com.qq.tars.protocol.tars./g' \
                "$file" > "adapted/${file##*/}"
        done
        javac -encoding UTF-8 -cp "$ANDROID_TEST_CP" -d classes adapted/*.java tars2android/prx/Config/cnst/*.java "$here/AndroidCodec.java"
        java -cp "classes:$ANDROID_TEST_CP" AndroidCodec
        cmp android.bin c.bin
        echo "Android codec and tars2c bytes match"
    fi
fi
if [[ $mode == all || $mode == cs-tup ]]; then
    compile_cs -out:tup.exe tars2cs/Com/QQ/{Demo,Codec,Config}/*.cs "$tup"/tup-csharp/{tars,util}/*.cs "$here/Legacy.cs"
    mono tup.exe
    cmp tup-model.bin c.bin
    cmp cs.bin tup.bin
    cmp cs.bin c.bin
    echo "C#, Tup.Tars and tars2c bytes match"
fi
