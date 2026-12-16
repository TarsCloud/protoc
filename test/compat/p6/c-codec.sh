#!/usr/bin/env bash
# The optional reference must be the original TarsCpp tars2c executable.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
tup=$(cd "$here/../../../../tup/tup-c" && pwd)
: "${TARSC_EXECUTABLE:?set the path to tarsc}"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
cp "$here/Codec.tars" .
cc -I"$tup" -c "$tup/Tars_c.c" -o runtime.o
build() {
    cc -std=c99 -I"$tup" -I"$1" "$1/Codec.c" "$here/codec.c" runtime.o -o "$1/test"
}
for check in true false; do
    "$TARSC_EXECUTABLE" --compat=tars2c --check-default="$check" --dir=current Codec.tars
    "$TARSC_EXECUTABLE" --c_out="check-default=$check:native" Codec.tars
    diff -ru current native
    build current
    if [[ -n ${LEGACY_TARS2C:-} ]]; then
        "$LEGACY_TARS2C" --check-default="$check" --dir=reference Codec.tars
        build reference
    fi
    for filled in 0 1; do
        current/test "$filled" current.bin current.bin
        if [[ -n ${LEGACY_TARS2C:-} ]]; then
            reference/test "$filled" reference.bin current.bin
            current/test "$filled" current.bin reference.bin
            cmp current.bin reference.bin
        fi
        cp current.bin "$check-$filled.bin"
    done
    rm current/test
done
if cmp -s true-0.bin false-0.bin; then echo "check-default was ignored" >&2; exit 1; fi
echo "C TUP codec checks passed"
