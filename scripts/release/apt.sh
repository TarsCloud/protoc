#!/usr/bin/env bash
# A flat signed APT repository, served by GitHub Releases at latest/download/.
set -euo pipefail
cd "$1"
export GNUPGHOME
GNUPGHOME=$(mktemp -d)
trap 'gpgconf --kill gpg-agent || :; rm -rf "$GNUPGHOME"' EXIT
printf '%s\n' "${APT_SIGNING_KEY:?}" | gpg --batch --import
unset APT_SIGNING_KEY
key=${APT_KEY_FINGERPRINT:?}
[[ $key =~ ^[0-9A-F]{40}$ ]]
gpg --batch --list-secret-keys "$key" >/dev/null
gpg --export "$key" > tarsc-archive-keyring.gpg
if [[ -f install-apt.sh ]]; then
    grep -Fxq "fingerprint=$key" install-apt.sh || { echo 'Unexpected APT trust anchor' >&2; exit 1; }
fi
dpkg-scanpackages --multiversion . /dev/null > Packages
test "$(grep -c '^Package: tarsc$' Packages)" = 3
gzip -n -9 -c Packages > Packages.gz
{
    echo "Origin: TarsCloud"
    echo "Label: tarsc"
    echo "Architectures: amd64 arm64 armhf"
    echo "Date: $(LC_ALL=C date -Ru)"
    echo 'SHA256:'
    for f in Packages Packages.gz; do
        printf ' %s %16d %s\n' "$(sha256sum "$f" | cut -d' ' -f1)" "$(stat -c %s "$f")" "$f"
    done
} > Release
gpg --batch --local-user "$key" --digest-algo SHA256 --clearsign -o InRelease Release
gpg --batch --local-user "$key" --digest-algo SHA256 --armor --detach-sign -o Release.gpg Release
gpgv --keyring "$PWD/tarsc-archive-keyring.gpg" InRelease
