#!/usr/bin/env bash
set -euo pipefail
tag=${GITHUB_REF_NAME:?}
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
test "$(gh api "repos/$GITHUB_REPOSITORY/releases/latest" --jq .tag_name)" = "$tag"
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
gh release download "$tag" -p tarsc.rb -p SHA256SUMS -D "$dir"
(cd "$dir" && grep '  tarsc.rb$' SHA256SUMS | sha256sum -c -)
grep -Fqx "  version \"${tag#v}\"" "$dir/tarsc.rb"
umask 077
printf '%s\n' "${TAP_DEPLOY_KEY:?}" > "$dir/key"
unset TAP_DEPLOY_KEY
gh api meta --jq '.ssh_keys[] | "github.com " + .' > "$dir/known_hosts"
export GIT_SSH_COMMAND="ssh -i $dir/key -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=$dir/known_hosts"
git clone --depth=1 git@github.com:TarsCloud/homebrew-tap.git "$dir/tap"
cd "$dir/tap"
mkdir -p Formula
cp "$dir/tarsc.rb" Formula/tarsc.rb
git add Formula/tarsc.rb
if git diff --cached --quiet; then exit 0; fi
git -c user.name='github-actions[bot]' -c user.email='41898282+github-actions[bot]@users.noreply.github.com' commit -m "tarsc ${tag#v}"
git push origin HEAD:main
