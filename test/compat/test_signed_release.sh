#!/usr/bin/env bash
# Exercise real executables against an isolated, local release mirror on Unix.
set -euo pipefail
cd "$(dirname "$0")/../.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/v2.0.0" "$tmp/latest" "$tmp/home"
go build -o "$tmp/signer" ./cmd/sign-lock
go build -o "$tmp/v2.0.0/tarsc" -ldflags="-X main.Version=2.0.0" ./cmd/tarsc
host=$(go env GOOS)-$(go env GOARCH)
(
    cd "$tmp/v2.0.0"
    python3 - "$host" <<'PY'
import hashlib, json, pathlib, sys, zipfile
host = sys.argv[1]
name = "tarsc-v2.0.0-" + host + ".zip"
with zipfile.ZipFile(name, "w", zipfile.ZIP_DEFLATED) as z:
    z.write("tarsc")
def digest(file):
    return hashlib.sha256(pathlib.Path(file).read_bytes()).hexdigest()
asset = dict(file=name, sha256=digest(name), binary_sha256=digest("tarsc"))
pathlib.Path("tarsc.lock").write_text(json.dumps(dict(version="2.0.0", platforms={host: asset})))
PY
)
cp "$tmp/v2.0.0/tarsc.lock" "$tmp/latest/"
key=$(openssl rand -hex 32 | "$tmp/signer" "$tmp/latest/tarsc.lock")
go build -o "$tmp/old" -ldflags="-X main.Version=1.9.0 -X github.com/TarsCloud/protoc/internal/distribution.ReleaseKey=$key" ./cmd/tarsc
unset TARSC_PUBLIC_KEY TARSC_BIN TARSC_EXECUTABLE
export HOME="$tmp/home" TARSC_MIRROR="file://$tmp" TARSC_OFFLINE=0 TARSC_CACHE_DIR="$tmp/cache"
tool=$("$tmp/old" install)
"$tool" check-update | grep 'update=true'
"$tool" upgrade
cmp "$tool" "$tmp/v2.0.0/tarsc"
TARSC_OFFLINE=1 "$tool" rollback
cmp "$tool" "$tmp/old"
echo 'Signed update and offline rollback passed'
