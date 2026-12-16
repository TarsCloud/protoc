#!/bin/sh
# Run a reviewed copy as root on Debian or Ubuntu after a stable release.
set -eu
[ "$(id -u)" = 0 ] || { echo 'Run with sudo sh install-apt.sh' >&2; exit 1; }
case $(dpkg --print-architecture) in
    amd64|arm64|armhf) ;;
    *) echo 'Unsupported Debian architecture' >&2; exit 1 ;;
esac
base=https://github.com/TarsCloud/protoc/releases/latest/download
fingerprint=AF305210D15678E464353944F8970F70B81937DC
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GNUPGHOME="$tmp"
curl --proto '=https' --proto-redir '=https' --retry 3 -fsSL "$base/tarsc-archive-keyring.gpg" -o "$tmp/key"
gpg --batch --import "$tmp/key"
gpg --batch --export "$fingerprint" > "$tmp/tarsc.gpg"
test -s "$tmp/tarsc.gpg" || { echo 'Incorrect TarsCloud APT key' >&2; exit 1; }
key=/etc/apt/keyrings/tarsc.gpg
source=/etc/apt/sources.list.d/tarsc.list
printf 'deb [signed-by=%s] %s/ ./\n' "$key" "$base" > "$tmp/tarsc.list"
if [ -e "$source" ] && ! cmp -s "$source" "$tmp/tarsc.list"; then
    echo "Review existing $source before installing" >&2
    exit 1
fi
install -d -m 0755 /etc/apt/keyrings
install -m 0644 "$tmp/tarsc.gpg" "$key"
install -m 0644 "$tmp/tarsc.list" "$source"
apt-get update
apt-get install -y tarsc
tarsc --version
