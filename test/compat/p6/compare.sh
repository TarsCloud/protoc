#!/usr/bin/env bash
# Compare legacy benchmark bytes and JSON content against the original SDK.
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
    cp "$here/Cases.tars" .
    for mode in plain json web; do
        if [[ $mode == plain ]]; then
            "$bin/tars2case" --dir="rich/$mode" Cases.tars
        else
            "$bin/tars2case" "--$mode" --dir="rich/$mode" Cases.tars
        fi
    done
    # TC_Json iterates an unordered_map, whose key order depends on the C++ STL.
    python3 - <<'PYJSON'
import json
from pathlib import Path
for directory in ('json', 'web', 'rich/json', 'rich/web'):
    for file in Path(directory).iterdir():
        file.write_text(json.dumps(json.loads(file.read_bytes()), sort_keys=True))
PYJSON
    if [[ -n ${PROTOC:-} ]]; then
        echo 'syntax="proto3"; package demo; message Msg { string text=1; } service Echo { rpc Say(Msg) returns (Msg); }' > sample.proto
        "$PROTOC" --plugin=protoc-gen-tars="$bin/pb2tarscpp" --tars_out=. sample.proto
        test -s sample.tars.h
    fi
)
generate "$old" "$tmp/old"
generate "$new" "$tmp/new"
diff -ru "$tmp/old" "$tmp/new"
echo "Equivalent output files (excluding inputs): $(find "$tmp/new" -type f ! -name "*.tars" ! -name sample.proto | wc -l)"
