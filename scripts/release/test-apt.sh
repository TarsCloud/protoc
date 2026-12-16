#!/usr/bin/env bash
# Use an isolated APT database and unpack into a temporary root. No system install.
set -euo pipefail
repo=$(cd "$1" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
chmod 755 "$tmp"
mkdir -p "$tmp/lists/partial" "$tmp/archives/partial"
touch "$tmp/status"
cp "$repo/tarsc-archive-keyring.gpg" "$tmp/key.gpg"
echo "deb [signed-by=$tmp/key.gpg] file:$repo ./" > "$tmp/sources.list"
opts=(-o "Dir::Etc::sourcelist=$tmp/sources.list" -o Dir::Etc::sourceparts=-
      -o "Dir::State::lists=$tmp/lists" -o "Dir::State::status=$tmp/status"
      -o "Dir::Cache::archives=$tmp/archives" -o Dir::Cache::pkgcache= -o Dir::Cache::srcpkgcache=)
apt-get "${opts[@]}" update
apt-get "${opts[@]}" -s install tarsc
cd "$tmp"
apt-get "${opts[@]}" download tarsc
dpkg-deb -x ./*.deb root
root/usr/bin/tarsc --version
