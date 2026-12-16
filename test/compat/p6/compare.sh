#!/usr/bin/env bash
# Compare the C++ compatibility package against the original SDK, including layouts.
set -euo pipefail
[[ $# == 2 ]] || { echo "usage: $0 OLD_BIN NEW_BIN" >&2; exit 2; }
old=$(cd "$1" && pwd)
new=$(cd "$2" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
generate() (
    bin=$1
    mkdir "$2"
    cd "$2"
    cp "$here/Sample.tars" .
    "$bin/tars2case" --dir=tars2case Sample.tars
    test -s tars2case/echo.case
    "$bin/tars2case" --json --dir=json Sample.tars
    "$bin/tars2case" --web --dir=web Sample.tars
    if [[ -n ${PROTOC:-} ]]; then
        echo 'syntax="proto3"; package demo; message Msg { string text=1; } service Echo { rpc Say(Msg) returns (Msg); }' > sample.proto
        "$PROTOC" --plugin=protoc-gen-tars="$bin/pb2tarscpp" --tars_out=. sample.proto
        test -s sample.tars.h
    fi
)
generate "$old" "$tmp/old"
generate "$new" "$tmp/new"
diff -ru "$tmp/old" "$tmp/new"
echo "Identical output files (excluding inputs): $(find "$tmp/new" -type f ! -name Sample.tars ! -name sample.proto | wc -l)"
