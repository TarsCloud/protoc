#!/usr/bin/env bash
# Upload as a draft first. Make the tag public only after checking every asset.
set -euo pipefail
tag=${GITHUB_REF_NAME:?}
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
cd "${1:?release directory required}"
test "v$(jq -r .version tarsc.lock)" = "$tag"
test "$(jq -r .commit tarsc.lock)" = "$(git rev-parse HEAD)"
test "$(git rev-parse HEAD)" = "$(git rev-parse "$tag^{commit}")"
sha256sum -c checksums.txt
sha256sum -c tarsc-sdk.sha256
sha256sum -c tarsc-compat.sha256
# Never replace published assets, even when the workflow is re-run.
releases=$(gh release list --limit 100 --json tagName,isDraft,isPrerelease)
if jq -e --arg tag "$tag" 'any(.[]; .tagName==$tag)' <<< "$releases" >/dev/null; then
    echo "::error::Release or draft already exists for $tag. Inspect it before retrying."
    exit 1
fi
latest=$(jq -r '.[]|select(.isDraft==false and .isPrerelease==false)|.tagName' <<< "$releases" |
    grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1 || true)
if [[ -n "$latest" && $(printf '%s\n' "$latest" "$tag" | sort -V | tail -1) != "$tag" ]]; then
    echo "::error::Refusing to downgrade stable channels from $latest to $tag"
    exit 1
fi
sha256sum * > SHA256SUMS
notes=$(mktemp)
cat > "$notes" <<NOTES
Install the host tool from the matching ZIP. Verify its digest against the signed tarsc.lock.
See [installation instructions](https://github.com/TarsCloud/protoc/blob/$tag/docs/release.md) for Homebrew, APT and WinGet.
The package managers may take additional time to update. WinGet requires community review.
NOTES
gh release create "$tag" --verify-tag --draft --title "tarsc $tag" --generate-notes --notes-file "$notes" ./*
# The API gives a server-side SHA-256 for assets uploaded to GitHub.com.
release_id=$(gh release view "$tag" --json databaseId --jq .databaseId)
gh api "repos/$GITHUB_REPOSITORY/releases/$release_id/assets?per_page=100" --jq '.[] | [.digest,.name] | @tsv' > "$RUNNER_TEMP/uploaded"
while read -r hash name; do
    grep -Fxq "sha256:$hash"$'\t'"$name" "$RUNNER_TEMP/uploaded" || {
        echo "::error::Upload verification failed for $name. Leaving release as draft."
        exit 1
    }
done < <(sha256sum *)
if [[ ${DRAFT:-false} != true ]]; then
    gh release edit "$tag" --draft=false --latest
fi
