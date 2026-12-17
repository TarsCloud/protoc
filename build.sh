#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
case "${1:-}" in
  test-handbook)
    shift
    exec bash "$SCRIPT_DIR/test/handbook/verify.sh" "$@" ;;
  test|test-codec|test-interop|test-all)
    target="$1"
    shift
    cd "$SCRIPT_DIR"
    case "$target" in
      test) exec go test ./... "$@" ;;
      test-codec) exec go run ./test/conformance/runner --matrix "$@" ;;
      test-interop) exec bash test/interop/run_4x4.sh "$@" ;;
      test-all)
        go test ./...
        if [[ -n ${TARS_DOCS_DIR:-} || -f "${TARS_ROOT:-$SCRIPT_DIR/..}/docs/dev/tarsc/demo/run.sh" ]]; then
          bash test/handbook/verify.sh docs boundaries
        fi
        go run ./test/conformance/runner --matrix
        exec bash test/interop/run_4x4.sh ;;
    esac
    ;;
esac
OUT_BASE="${1:-${SCRIPT_DIR}/../tarsc-bin}"
mkdir -p "$OUT_BASE"
OUT_BASE="$(cd "$OUT_BASE" && pwd)"
cd "$SCRIPT_DIR"

version="${TARSC_VERSION:-2.0.0-dev}"
commit="$(git rev-parse HEAD 2>/dev/null || echo unknown)"
if [[ "$commit" != unknown && -n "$(git status --porcelain -- cmd pkg internal compat go.mod)" ]]; then
  commit="$commit-dirty"
fi
stamp="${TARSC_BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$ && "$stamp" =~ ^[0-9TZ:-]+$ ]] ||
  { echo 'Invalid TARSC_VERSION or TARSC_BUILD_DATE' >&2; exit 1; }
flags="-s -w -X main.Version=$version -X main.Commit=$commit -X main.BuildDate=$stamp"
if [[ -n "${TARSC_PUBLIC_KEY:-}" ]]; then
  [[ "$TARSC_PUBLIC_KEY" =~ ^[[:xdigit:]]{64}$ ]] || { echo 'Invalid Ed25519 public key' >&2; exit 1; }
  flags="$flags -X github.com/TarsCloud/protoc/internal/distribution.ReleaseKey=$TARSC_PUBLIC_KEY"
fi
for target in darwin-arm64 darwin-amd64 linux-amd64 linux-arm64 linux-armv7 windows-amd64 windows-arm64; do
  bin=tarsc
  if [[ "$target" == windows-* ]]; then bin=tarsc.exe; fi
  echo "Building $target $version ($commit)"
  arch="${target#*-}"
  if [[ "$arch" == armv7 ]]; then arch=arm; fi
  CGO_ENABLED=0 GOARM=7 GOOS="${target%-*}" GOARCH="$arch" \
    go build -trimpath -buildvcs=false -ldflags="$flags" -o "$OUT_BASE/$target/$bin" ./cmd/tarsc
done
go run ./cmd/package "$OUT_BASE" "$version" "$commit" "$stamp"
mkdir -p "$OUT_BASE/scripts"
cp scripts/install-tarsc.{sh,ps1} "$OUT_BASE/scripts/"
