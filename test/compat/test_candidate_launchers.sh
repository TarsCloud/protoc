#!/usr/bin/env bash
# Exercise the release bootstrap paths without touching any checkout's lock.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
assets=$(cd "${1:?pass the output directory of build.sh}" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
unset TARSC_EXECUTABLE TARSC_BIN TARSC_TEST_SDK P7_MIXED PYTHONOPTIMIZE
export TARSC_OFFLINE=1 GOWORK=off
export TARSC_CACHE_DIR="$tmp/go-cache" TARSC_TEST_GO_MODULE="$tmp/tars2go"
cp -R "$here/../../../go/tars/tools/tars2go" "$TARSC_TEST_GO_MODULE"
cp "$assets/tarsc.lock" "$TARSC_TEST_GO_MODULE/"
(cd "$TARSC_TEST_GO_MODULE" && go build -o "$tmp/launcher" .)
"$tmp/launcher" --install-tarsc --assets "$assets"
python3 "$here/test_go_python.py" --language go
unset TARSC_TEST_GO_MODULE
export TARSC_CACHE_DIR="$tmp/web-cache" TARSC_TEST_ASSETS="$assets"
python3 "$here/test_node.py"
