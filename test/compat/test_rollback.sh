#!/usr/bin/env bash
# Rehearse a local package rollback without modifying a shared SDK or cache.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
unset TARSC_EXECUTABLE TARSC_BIN
export TARSC_OFFLINE=1 TARSC_CACHE_DIR="$work/cache"
prefix="$work/shared tools"
previous=${1:?Pass a previous package directory}
current=${2:-"$root/dist"}
installer="${TARSC_CLI:-$current/tarsc}"
for stage in before trial restored; do
    assets=$previous
    if [[ $stage == trial ]]; then assets=$current; fi
    exe=$("$installer" install --prefix "$prefix" --lock "$assets/tarsc.lock" --assets "$assets")
    "$exe" --compat=tars2cpp --with-tars --dir="$work/$stage" "$root/hello.tars"
    python3 -c 'import hashlib, pathlib, sys; print(hashlib.sha256(pathlib.Path(sys.argv[1]).read_bytes()).hexdigest())' "$exe" >"$work/$stage.sha"
    echo "$stage $(cat "$work/$stage.sha")"
    if [[ $stage == trial ]]; then
        if cmp -s "$work/before.sha" "$work/trial.sha"; then
            echo "Choose two distinct builds" >&2
            exit 1
        fi
    elif [[ $stage == restored ]]; then
        cmp "$work/before.sha" "$work/restored.sha"
        cmp "$work/before/hello.h" "$work/restored/hello.h"
        TARSC_EXECUTABLE="$exe" python3 -B "$root/test/compat/test_mixed.py" --language cpp
    fi
    "$installer" uninstall --prefix "$prefix" --lock "$assets/tarsc.lock"
    test ! -e "$exe"
done
echo "Offline rollback passed"
