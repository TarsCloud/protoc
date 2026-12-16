#!/usr/bin/env bash
# One-time maintainer setup. Never copy a user's gh login token into Actions.
set -euo pipefail
umask 077
cd "$(dirname "$0")/../.."
repo=TarsCloud/protoc
tap=TarsCloud/homebrew-tap
dir=${TARSC_KEY_DIR:-$HOME/.config/tarsc-release}
mkdir -p "$dir"
chmod 700 "$dir"
tmp=$(mktemp -d /tmp/tarskeys.XXXXXXXX)
export GNUPGHOME="$tmp/gnupg"
mkdir -m 700 "$GNUPGHOME"
trap 'gpgconf --kill gpg-agent || :; rm -rf "$tmp"' EXIT
gh api "repos/$repo/environments" --jq '.environments[].name' > "$tmp/envs"
if ! grep -qx release "$tmp/envs"; then
    gh api --silent -X PUT "repos/$repo/environments/release" --input - <<'JSON'
{"deployment_branch_policy":{"protected_branches":false,"custom_branch_policies":true}}
JSON
fi
env_api="repos/$repo/environments/release"
gh api "$env_api" --jq '.deployment_branch_policy.custom_branch_policies' | grep -qx true || {
    echo "Configure a release environment restricted to version tags" >&2; exit 1;
}
gh api "$env_api/deployment-branch-policies" --jq '.branch_policies[] | [.type,.name] | @tsv' > "$tmp/policies"
if [[ ! -s "$tmp/policies" ]]; then
    gh api --silent -X POST "$env_api/deployment-branch-policies" -f name='v*' -f type=tag
elif [[ $(cat "$tmp/policies") != $'tag\tv*' ]]; then
    echo 'Review existing environment policies before adding keys' >&2; exit 1
fi
gh secret list -R "$repo" --env release --json name --jq '.[].name' > "$tmp/secrets"
gh variable list -R "$repo" --json name --jq '.[].name' > "$tmp/vars"
set_secret() {
    if ! grep -qx "$1" "$tmp/secrets"; then
        gh secret set "$1" -R "$repo" --env release < "$2"
    fi
}
pin() {
    if grep -qx "$1" "$tmp/vars"; then
        [[ $(gh variable get "$1" -R "$repo") == "$2" ]] || { echo "Refusing to rotate $1"; exit 1; }
    else
        gh variable set "$1" -R "$repo" --body "$2"
    fi
}
for pair in TARSC_SIGNING_SEED:seed.hex APT_SIGNING_KEY:apt.asc TAP_DEPLOY_KEY:tap; do
    if grep -qx "${pair%:*}" "$tmp/secrets" && [[ ! -s "$dir/${pair#*:}" ]]; then
        echo "Restore original key backup in $dir first" >&2; exit 1
    fi
done
[[ -s $dir/seed.hex ]] || openssl rand -hex 32 > "$dir/seed.hex"
touch "$tmp/lock"
pub=$(go run ./cmd/sign-lock "$tmp/lock" < "$dir/seed.hex")
pin TARSC_PUBLIC_KEY "$pub"
set_secret TARSC_SIGNING_SEED "$dir/seed.hex"
if [[ ! -s $dir/apt.asc ]]; then
    gpg --batch --pinentry-mode loopback --passphrase '' --quick-generate-key 'TarsCloud tarsc APT signing' rsa3072 sign 0
    gpg --batch --armor --export-secret-keys > "$dir/apt.asc"
else
    gpg --batch --import "$dir/apt.asc"
fi
fpr=$(gpg --with-colons --list-secret-keys | awk -F: '$1=="fpr" && !key {key=$10} END{print key}')
[[ $fpr =~ ^[0-9A-F]{40}$ ]]
pin APT_KEY_FINGERPRINT "$fpr"
set_secret APT_SIGNING_KEY "$dir/apt.asc"
gpg --export "$fpr" > "$dir/tarsc-archive-keyring.gpg"
[[ -s $dir/tap ]] || ssh-keygen -q -t ed25519 -N '' -C tarsc-release -f "$dir/tap"
gh api "repos/$tap/keys" --jq '.[] | select(.read_only==false) | .key' > "$tmp/keys"
if ! grep -qF "$(cut -d' ' -f2 "$dir/tap.pub")" "$tmp/keys"; then
    gh api --silent -X POST "repos/$tap/keys" -f title=tarsc-release -f key="$(cat "$dir/tap.pub")" -F read_only=false
fi
set_secret TAP_DEPLOY_KEY "$dir/tap"
echo "Release keys configured. Protect the backup at $dir"
