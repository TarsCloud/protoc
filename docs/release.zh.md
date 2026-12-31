# tarsc 安装与自动发布

[English](release.md) · [GitHub Releases](https://github.com/TarsCloud/protoc/releases) · [项目锁和离线安装](distribution.zh.md)

各渠道复用同一批主机二进制。运行 `tarsc --version` 检查安装结果。交叉编译时请选择构建主机的工具。

## macOS 和 Linux 上的 Homebrew

```sh
brew tap tarscloud/tap
brew install tarscloud/tap/tarsc
```

若 Homebrew 要求确认信任，请先查看 [Formula](https://github.com/TarsCloud/homebrew-tap/blob/main/Formula/tarsc.rb)，再执行 `brew trust --formula tarscloud/tap/tarsc` 并重试。支持 Intel 和 ARM64。升级用 `brew update && brew upgrade tarscloud/tap/tarsc`。

## Debian 和 Ubuntu

需要 curl、GnuPG 和 APT。首次安装时先下载并检查 [配置脚本](../scripts/install-apt.sh)，核对仓库公钥指纹 `AF305210D15678E464353944F8970F70B81937DC`。脚本仅为 Tars 源指定专用密钥。

```sh
curl -fL https://github.com/TarsCloud/protoc/releases/latest/download/install-apt.sh -o install-apt.sh
less install-apt.sh
sudo sh install-apt.sh
```

后续使用 `sudo apt-get update && sudo apt-get install tarsc`。支持 amd64、arm64 和 armhf。使用 `sudo apt-get remove tarsc` 卸载。若不再订阅，移除 `/etc/apt/sources.list.d/tarsc.list` 和 `/etc/apt/keyrings/tarsc.gpg`。

该源是 GitHub Releases 上的签名平铺仓库，仅提供最新稳定版。若无法访问重定向的 GitHub 资产，可从指定发布页取得对应架构的 DEB，校验后执行 `sudo apt install ./tarsc_版本_架构.deb`。项目需要旧版时，优先按项目锁安装。

## Windows

微软社区审核收录后执行：

```powershell
winget install --id TarsCloud.Tarsc -e
```

升级用 `winget upgrade --id TarsCloud.Tarsc -e`。审核期间可下载 Windows x64 或 ARM64 的 ZIP，按[手动安装说明](distribution.zh.md)操作。清单以 `winget.zip` 随发行版发布。

## 维护者发布

1. 在 **TarsCloud/protoc** 仓库确认工作流、脚本、源码、兼容包源码、测试及配置都已提交并在远端可用。在 GitHub 规则集中限制 `v*` 标签的创建、修改和删除权限。只有受信任的维护者应能创建发布标签。
2. 推送全新的稳定版标签。下列版本仅为示例。不要重新指向、复用或覆盖旧标签。

```sh
git tag -a v2.0.0 -m "tarsc 2.0.0"
git push origin refs/tags/v2.0.0
```

3. 在 [Actions](https://github.com/TarsCloud/protoc/actions/workflows/compat.yml) 查看进度。仅接受无前导零的 `vX.Y.Z`。候选包只构建一次，原生矩阵和兼容测试通过后，核对提交、ZIP 和程序摘要，生成 DEB、Formula 和 WinGet 清单。Linux ARMv7 只交叉构建。签名锁与 APT 索引采用不同密钥。先上传草稿，逐件核对 GitHub 返回的 SHA-256 后公开并设为 Latest。禁止自动降级。
4. 公开后并行更新 Homebrew Tap、同步 CNB 并验证 WinGet 安装。APT 直接使用最新 Release。发布完成后在各语言项目同步本次发布的原始锁与安装脚本，避免同版本重编导致摘要不匹配。

## 一次性配置和恢复

- 需要有仓库管理权限的 GitHub CLI、Go、OpenSSL、GnuPG、SSH。先准备公开的 `TarsCloud/homebrew-tap` 仓库及 main 分支。运行 `bash scripts/release/bootstrap.sh` 初始化签名与 Tap 密钥。已有环境无需再建。脚本拒绝直接轮换已有密钥。将 `~/.config/tarsc-release` 作为敏感备份妥善保管，切勿提交。切换维护机器时先恢复原备份。任何公钥轮换均需同步核对已发布客户端及安装脚本中的信任配置。
- 仓库变量为 `TARSC_PUBLIC_KEY`、`APT_KEY_FINGERPRINT`。仅允许 `v*` 标签使用的 `release` 环境保管 `TARSC_SIGNING_SEED`、`APT_SIGNING_KEY` 和仅限 Tap 的 `TAP_DEPLOY_KEY`。
- 对包含此流程的新正式标签，自动发布和手动重试 WinGet 都先运行[原生验证](../.github/workflows/verify-winget.yml)。Windows x64 和 ARM64 分别用同一份 `winget.zip` 验证清单、安装对应架构的软件包、刷新 PATH、核对程序 SHA-256、运行 `tarsc --version` 和 `tarsc --help`，最后卸载。两项全部成功且提交时清单摘要仍一致，才会向微软提交 PR。失败时保留公开 Release，其他渠道独立运行。旧标签沿用当时的工作流。
- WinGet 需要可向 [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs) 提交 PR 的专用账号。按 [微软说明](https://github.com/microsoft/winget-create/blob/main/doc/token.md) 建立具有 `public_repo` 权限的 classic PAT，在终端交互运行 `gh secret set WINGET_TOKEN --env release -R TarsCloud/protoc`。令牌缺失时保留清单并报告警告，不自动提交 PR。
- Tap 更新后，CI 会在 Ubuntu 和 macOS 实际安装公开发布的最新版。可用 `gh workflow run verify-install.yml --ref main` 单独复测，不会重新发布。
- 提交 WinGet PR 前会自动将 `ruanshudong/winget-pkgs` 的 `master` 快进到微软上游。若分支分叉或令牌权限不足，流程停止。上游包含工作流变更时，专用 classic PAT 还需 `workflow` 权限。先同步或修复权限，再重试 WinGet 渠道。

- 只重试一个渠道时使用已发布的标签运行 `gh workflow run channels.yml --ref v2.0.0 -f channel=brew` 或将 `brew` 改成 `winget`。先检查微软仓库是否已有同版 PR。Tap 仅接受当前 Latest。不要重新打标签。
- 未公开的失败草稿需要核查后手动处理。已公开版本有误时发布更高的补丁版本。手动运行兼容工作流并指定已有标签和 `draft_release=true` 只会创建未发布草稿，不能覆盖已有发行版。普通 PR 不读取发布密钥。

## CNB Maven 镜像

推送正式标签并公开 GitHub Release 后，CI 验证锁文件签名和七个平台的 ZIP，再同步到 专用的 `tarsyun/tarsc` 仓库。普通构建和草稿不会上传。

按 [CNB Maven 文档](https://docs.cnb.cool/zh/artifact/maven.html) 创建有目标制品库写权限的令牌，运行 `gh secret set CNB_MAVEN_TOKEN --env release -R TarsCloud/protoc` 交互录入。缺少令牌时自动发布会告警并跳过镜像。配置后可用 `gh workflow run channels.yml --ref v2.0.0 -f channel=cnb` 单独补发，替换为包含该工作流的已发布标签。

Maven 坐标为 `tars:tarsc`，版本去掉前缀 `v`。ZIP 的 classifier 对应 `tarsc.lock` 的平台名。以 Linux x86-64 为例，下载后用锁文件中的 `platforms.linux-amd64.sha256` 核对 ZIP。镜像中的锁文件和签名分别为 `tarsc-2.0.0.lock` 和 `tarsc-2.0.0-signature.sig`。

```sh
version=2.0.0
curl -fL "https://maven.cnb.cool/tarsyun/tarsc/-/packages/tars/tarsc/$version/tarsc-$version-linux-amd64.zip" -o "tarsc-v$version-linux-amd64.zip"
```

## WinGet 审核跟踪

提交工具返回的 PR 链接会写入 Actions 摘要和 [GitHub Deployments](https://github.com/TarsCloud/protoc/deployments) 的 `winget-catalog` 环境。每个 PR 单独记录。默认分支的跟踪工作流计划在每小时第 25 分钟检查，实际启动时间取决于 GitHub 调度。查询使用仓库的 `GITHUB_TOKEN`，无需向定时任务提供发布密钥。

可选仓库变量 `WINGET_WATCH` 指定需要额外提醒的一组 PR。JSON 字段包括提交账号 `owner`、带时区的开始时间 `start` 和列表 `targets`。每项提供微软 PR 编号 `pr`、无 v 前缀的版本 `version` 和作者留言编号 `comment`。脚本在本仓库的汇总 Issue 中 @ 提交账号，状态不变时不重复通知。从开始时间和对应留言时间中较晚的一刻起算，满 24 小时后对尚待人工答复的 PR 集中提醒一次。工作流不会向微软留言。所有 PR 结束后自动关闭汇总 Issue，手动关闭也会停止该组提醒。

- 等待审核、自动检查通过和等待合并时只更新状态。出现阻塞、需要作者反馈、签署 CLA 或校验错误时，在本仓库按版本创建或更新一条 Issue，包含上游链接、失败标签和处理建议。需要作者回复时请及时在微软 PR 中处理。参见[微软的状态标签说明](https://learn.microsoft.com/en-us/windows/package-manager/package/repository)。
- 跟踪器核对 PR 当前提交上微软的 `license/cla` 检查。只有明确未签署时才提醒签署。检查已通过但仍有 `Needs-CLA` 标签时，等待维护者移除标签。检查结果不明确时稍后重查。等待期间只更新已有的自动 Issue。验证通过后仍需等待人工批准。
- PR 合并后，Windows 任务用 `winget show --id TarsCloud.Tarsc --exact --version <版本> --source winget` 检查指定版本。合并满 24 小时仍查询不到会提醒维护者，后续继续检查。查到后关闭相关自动 Issue，停止查询该 PR。PR 关闭但未合并时保留 Issue 并停止轮询该 PR。
- 提交失败、没有捕获链接或登记失败时先查看 Issue 中的运行日志。若已有微软 PR，使用下列命令补登记或恢复跟踪，替换编号即可。工作流会核对改动是否仅涉及同一版本的 TarsCloud.Tarsc 清单，且对应发布标签必须存在。省略 `-f pr=...` 会立即检查所有待处理记录。

```sh
gh workflow run winget-review.yml --ref main -f pr=123456
```

本地测试运行 `python3 test/compat/test_winget_review.py`。测试模拟 GitHub 和 WinGet 调用，不需要凭据。

### 自动请求可执行文件复核

从 1.1.6 起，每小时检查已登记的 `ruanshudong/winget-pkgs` 提交。若开放的 PR 带有 `Validation-Executable-Error`，跟踪任务会调度固定标签 `v-winget-review-1` 的 `winget-admin.yml`。它在 `release` 环境内重新核对 PR 和两种架构的验证记录，通过 `WINGET_TOKEN` 在微软 PR 中请求管理员按 1.1.2 的方式复核。已有请求或检测参数指令时跳过。只有 CLA 提示时不会留言。

`v-winget-review-*` 是自动化专用标签，排除在正式发布和手册构建之外。更新留言逻辑时应新建专用标签，同时更新脚本中的 `WORKER_TAG` 和工作流的标签条件。不要移动旧标签。
