#!/usr/bin/env bash
# Test tag guards and upload failure handling without any remote or credentials.
set -euo pipefail
script=$(cd "$(dirname "$0")/../.." && pwd)/scripts/release/publish.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export RUNNER_TEMP="$tmp" GITHUB_REF_NAME=v2.0.0 GITHUB_REPOSITORY=example/test
mkdir "$tmp/repo" "$tmp/bin"
cd "$tmp/repo"
git init -q
git -c user.name=test -c user.email=test@example.org -c commit.gpgsign=false commit --allow-empty -qm test
git -c tag.gpgsign=false tag v2.0.0
mkdir assets
cd assets
printf '{"version":"2.0.0","commit":"%s"}' "$(git rev-parse HEAD)" > tarsc.lock
for file in checksums.txt tarsc-sdk.sha256 tarsc-compat.sha256; do sha256sum tarsc.lock > "$file"; done
cat > "$tmp/bin/gh" <<'MOCK'
#!/usr/bin/env bash
set -eu
case "$1 $2" in
    "release list") echo "${EXISTING:-[]}" ;;
    "release create") [[ "$*" == *--draft* ]]; touch "$RUNNER_TEMP/draft" ;;
    "release view") echo 123 ;;
    "api repos/"*) sha256sum * | awk '{print "sha256:"$1"\t"$2}' | grep -v "${OMIT:-NO_MATCH}" ;;
    "release edit") [[ "$*" == *--draft=false* ]]; touch "$RUNNER_TEMP/published" ;;
    *) exit 1 ;;
esac
MOCK
chmod +x "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH"
for version in v2.0.0 v3.0.0; do
    if EXISTING="[{\"tagName\":\"$version\",\"isDraft\":false,\"isPrerelease\":false}]" bash "$script" .; then exit 1; fi
    test ! -f "$tmp/draft"
done
if OMIT=tarsc.lock bash "$script" .; then exit 1; fi
test -f "$tmp/draft" && test ! -f "$tmp/published"
rm SHA256SUMS
DRAFT=true bash "$script" .
test ! -f "$tmp/published"
rm SHA256SUMS
DRAFT=false bash "$script" .
test -f "$tmp/published"
echo 'Release simulation passed'
