# Install and release tarsc

[中文](release.zh.md) · [Releases](https://github.com/TarsCloud/protoc/releases) · [Offline and project-pinned installs](distribution.md)

Verify installation with `tarsc --version`.

- **Homebrew** on macOS and Linux, Intel and ARM64. Run `brew tap tarscloud/tap` and `brew install tarscloud/tap/tarsc`. If prompted, review the [formula](https://github.com/TarsCloud/homebrew-tap/blob/main/Formula/tarsc.rb), then run `brew trust --formula tarscloud/tap/tarsc` and retry.
- **Debian and Ubuntu** on amd64, arm64 and armhf. Install curl and GnuPG, then download and inspect the [APT setup script](../scripts/install-apt.sh). Verify the key fingerprint against `AF305210D15678E464353944F8970F70B81937DC`. It uses a dedicated Signed-By keyring and a flat repository hosted on the latest GitHub Release.
- **Windows** on x64 and ARM64. After community approval run `winget install --id TarsCloud.Tarsc -e`. Use the matching ZIP while approval is pending.

```sh
curl -fL https://github.com/TarsCloud/protoc/releases/latest/download/install-apt.sh -o install-apt.sh
less install-apt.sh
sudo sh install-apt.sh
# Subsequent upgrades
sudo apt-get update && sudo apt-get install tarsc
```

## Maintainers

Protect version tags and restrict the release environment to trusted `v*` tags. With a public TarsCloud/homebrew-tap repository on main, run `bash scripts/release/bootstrap.sh` once. Securely back up `~/.config/tarsc-release`. Configure a dedicated classic PAT with public_repo scope using `gh secret set WINGET_TOKEN --env release -R TarsCloud/protoc` following [Microsoft's instructions](https://github.com/microsoft/winget-create/blob/main/doc/token.md). Without it the manifests are included in the release and submission is skipped.

After merging the complete workflow and compiler changes into TarsCloud/protoc, push a new stable tag such as `v2.0.0`. The [workflow](../.github/workflows/compat.yml) builds seven ZIPs, runs native and compatibility tests, validates the packages, signs the lock and APT index, and checks GitHub asset hashes before publishing. APT tracks Latest. Homebrew, CNB Maven and WinGet run separately after publication. Copy the released lock into consumer repositories without rebuilding.

For new stable tags containing this workflow, both automatic submission and manual WinGet retries require [native verification](../.github/workflows/verify-winget.yml). Windows x64 and ARM64 runners validate the same `winget.zip`, install the matching package, refresh PATH, verify the executable SHA-256, run `tarsc --version` and `tarsc --help`, then uninstall. Submission requires both jobs to succeed and the manifest archive digest to remain unchanged. A failure leaves the public Release and other channels intact. Older tags retain their original workflows.

After the tap updates, CI installs the public packages on Ubuntu and macOS. Run `gh workflow run verify-install.yml --ref main` to repeat these checks without publishing.

Before submitting WinGet manifests, CI fast-forwards `ruanshudong/winget-pkgs` on `master` to Microsoft upstream. Divergence or insufficient access stops submission. Upstream workflow changes require the additional `workflow` scope on the dedicated classic PAT. Resolve divergence or permissions before retrying the channel.

To retry one channel, run `gh workflow run channels.yml --ref v2.0.0 -f channel=brew` or select `winget` after checking for an existing PR. Inspect failed drafts before retrying. Never move an existing tag. Publish fixes under a higher patch version.

## CNB Maven mirror

After a stable tag push publishes a GitHub Release, CI verifies the lock signature and all seven host ZIPs before mirroring them to the dedicated Maven repository `tarsyun/tarsc`. Local builds and drafts skip publication.

Create a token with write access to the target repository following the [CNB Maven guide](https://docs.cnb.cool/zh/artifact/maven.html). Enter it interactively with `gh secret set CNB_MAVEN_TOKEN --env release -R TarsCloud/protoc`. Automatic publication warns and skips the mirror if the token is missing. Retry with `gh workflow run channels.yml --ref v2.0.0 -f channel=cnb` using a published tag that includes this workflow.

Use Maven coordinates `tars:tarsc` with the version stripped of its leading `v`. ZIP classifiers match platform names in `tarsc.lock`. For the Linux x86-64 example below, verify the ZIP against `platforms.linux-amd64.sha256` in the lock. The mirrored lock and signature are named `tarsc-2.0.0.lock` and `tarsc-2.0.0-signature.sig`.

```sh
version=2.0.0
curl -fL "https://maven.cnb.cool/tarsyun/tarsc/-/packages/tars/tarsc/$version/tarsc-$version-linux-amd64.zip" -o "tarsc-v$version-linux-amd64.zip"
```

## WinGet review tracking

After submission, the Actions summary and the `winget-catalog` deployment record contain the upstream PR link. The default branch checks active submissions hourly at minute 25. Author feedback, validation failures and unmerged closures create or update one Issue per version in this repository. Respond on the Microsoft PR. See [Microsoft's review labels](https://learn.microsoft.com/en-us/windows/package-manager/package/repository).

To request notifications for a group of PRs, set the optional repository variable `WINGET_WATCH` to JSON with the author login `owner`, a timezone-aware `start` and a `targets` array. Each target specifies the PR number `pr`, the bare `version` and the author's issue comment ID `comment`. A local GitHub Issue mentions the author on changes and sends one combined reminder for unanswered PRs after 24 hours from the later of the start and the respective comment. The workflow never posts to Microsoft. Closing the summary Issue stops notifications for that group. It closes automatically when all PRs finish.

The tracker checks Microsoft’s `license/cla` result on the current PR head. Only an explicit unsigned result prompts a signature. If the check passes but `Needs-CLA` remains, wait for a maintainer to remove the label. Inconclusive checks are retried. While waiting, the tracker updates existing bot Issues without opening new ones. Validation still requires moderator approval.

After a merge, a Windows runner checks the exact version with `winget show`. A delay of 24 hours triggers an Issue. Verification closes the automated Issue and ends tracking. An unmerged closure stops polling until the PR is registered again. To register a missing or reopened PR, run `gh workflow run winget-review.yml --ref main -f pr=123456` with the Microsoft PR number. Omit the input to check all pending records immediately. The scheduled job needs no submission token.

### Automatic executable review requests

Starting with 1.1.6, the hourly tracker checks registered submissions from `ruanshudong/winget-pkgs`. An open PR with `Validation-Executable-Error` triggers `winget-admin.yml` at the pinned tag `v-winget-review-1`. The worker rechecks the PR and both native verification jobs before using the release environment's `WINGET_TOKEN` to request the same metadata review as in 1.1.2. It skips existing requests and metadata commands. A CLA label alone never triggers a comment.

Tags matching `v-winget-review-*` are reserved for automation and excluded from release and handbook builds. To update the worker, select a fresh tag in both `WORKER_TAG` and the workflow guard, then push that tag without moving prior tags.
