#!/usr/bin/env bash
# Exercise two independent projects on the same cache without a global install.
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
assets="$(cd "$1" && pwd)"
gradle="${GRADLE:-gradle}"
installer="${TARSC_CLI:-$assets/tarsc}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
export TARSC_CACHE_DIR="$work/cache" TARSC_OFFLINE=1
unset TARSC_EXECUTABLE TARSC_BIN
for project in gradle cargo; do
    mkdir -p "$work/$project/idl"
    cp "$root/hello.tars" "$work/$project/idl/"
    cp "$assets/tarsc.lock" "$work/$project/"
done
cd "$work/gradle"
cp "$root/integration/gradle/tarsc.gradle.kts" build.gradle.kts
echo 'rootProject.name = "consumer"' >settings.gradle.kts
compiler=$("$installer" resolve --assets "$assets")
TARSC_EXECUTABLE="$compiler" "$gradle" --offline generateTars
find build/generated/tars -name '*.java' | grep '\.java$'
cd "$work/cargo"
cp "$root/integration/cargo/build.rs" .
printf '[package]\nname="consumer"\nversion="0.1.0"\nedition="2021"\n' >Cargo.toml
mkdir src
echo 'const _: &str = include_str!(concat!(env!("OUT_DIR"), "/hello.rs"));' >src/lib.rs
second=$("$installer" resolve)
[[ "$compiler" == "$second" ]]
TARSC_EXECUTABLE="$second" CARGO_TARGET_DIR="$work/target" cargo build --offline
echo "Gradle and Cargo used the same compiler: $compiler"
