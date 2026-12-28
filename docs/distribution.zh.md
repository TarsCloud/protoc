# tarsc 候选包使用指南

[English](distribution.md) · [复跑互通测试](../test/compat/README.zh.md)

这是开发预览，尚未发布正式版本。选择运行编译器的机器对应的包。交叉编译业务服务时仍按构建机选包。预编译程序本身无需 Go 或 Python。

## P13 一键安装

在带有 `tarsc.lock` 和 `scripts/` 的语言项目中执行 `sh scripts/install-tarsc.sh`，Windows PowerShell 执行 `.\scripts\install-tarsc.ps1`。离线安装时追加 `--assets 目录` 或 `-Assets 目录`。构建入口使用 `--ensure`（PowerShell 用 `-Ensure`），优先校验本机工具和共享缓存，缺少匹配版本时自动安装。环境变量 `TARSC_AUTO_INSTALL=0` 将此模式限制为只查找，`TARSC_OFFLINE=1` 禁止下载。`--resolve`（`-Resolve`）始终只查找。显式安装不受自动安装开关影响。当前开发版需同批 ZIP 或已配置的 TARSC_MIRROR。下文 P8、P9 的随包 SDK 描述适用于历史发行包。

将环境变量 `TARSC_ASSETS_DIR` 设为宿主机 ZIP 所在目录的绝对路径。CNB 原文件名和锁文件中的名称均可使用。缺包时默认尝试下载，设置 `TARSC_OFFLINE=1` 可禁止联网。校验失败会停止安装。

显式指定的 `--assets` 或 `-Assets` 优先于环境变量，缺包时直接报错。两个文件同时存在时优先使用锁文件名。

## 直接安装预编译程序

从可信渠道取得构建主机对应的 ZIP，先核对压缩包摘要，再解压并进入该目录。安装、卸载、解析锁文件和组装 SDK 都由同一个 Go 可执行文件完成。只安装当前程序时无需锁文件、网络、Go 或 Python。

```bash
./tarsc install --prefix "$HOME/.local" --alias tars2cpp
"$HOME/.local/bin/tarsc" --version
./tarsc uninstall --prefix "$HOME/.local"
```

Windows 使用 `.\tarsc.exe install --prefix C:\Tars`。卸载时从解压目录运行同一版本的程序，避免 Windows 占用被删除的文件。无锁模式只操作与当前程序摘要一致的版本。安装器保留原有文件，兼容旧版安装记录，安装目录须支持硬链接。若项目锁定版本，请显式传入 --lock，允许用新版工具管理旧包。

## 构建和安装

从编译器仓库根目录运行。只构建本机程序可用 `go build -o tarsc ./cmd/tarsc`。制作完整候选包需要 Go 1.25+ 和 Bash。有 Git 元数据时构建脚本记录源码提交，未提交的源码会带 dirty 标记。

```bash
bash build.sh dist
./dist/tarsc install --lock dist/tarsc.lock --assets dist --prefix "$HOME/.local"
"$HOME/.local/bin/tarsc" --version
"$HOME/.local/bin/tarsc" -o cpp:gen/cpp -o java:gen/java --manifest_out=gen/files.json hello.tars
./dist/tarsc uninstall --lock dist/tarsc.lock --prefix "$HOME/.local"
```

已有候选包可跳过构建，将校验过的宿主机程序、可信锁文件和 ZIP 放入 dist。回退时用当前锁卸载，再用上一批锁和 ZIP 安装，缓存保留。

## 项目共用

将已验证的 tarsc.lock 提交到业务仓库。使用可信来源获得锁文件，包和可执行程序分别校验 SHA-256。运行 `./dist/tarsc resolve --lock dist/tarsc.lock --assets dist` 获取绝对路径，将它作为 TARSC_EXECUTABLE 传给构建任务。参见 [Gradle](../integration/gradle/tarsc.gradle.kts) 与 [Cargo](../integration/cargo/build.rs) 示例，均假定项目有 idl/hello.tars。这些示例仅验证代码生成。

1. 指定 TARSC_EXECUTABLE 或兼容变量 TARSC_BIN 时必须指向同一个匹配程序。错误直接终止。
2. 依次查找 PATH 和缓存。缓存默认在 ~/.tars/versions，可用 TARSC_CACHE_DIR 覆盖，按版本、平台和程序摘要隔离。
3. 缺包时优先读取 --assets。设置 TARSC_OFFLINE=1 禁止下载。联网默认从 CNB Maven 下载。设置 TARSC_MIRROR 后改从镜像下的 v版本号/文件名获取。镜像不得改变锁定的摘要。损坏时检查锁和包是否同批次，校验失败不会将文件写入缓存。

## CLI 和兼容范围

- 保留 -o、--语言_out、--语言_opt、-I 和 --dependency_out。--manifest_out 或 --manifest 将实际生成的代码文件路径按序写入 JSON 的 files 数组，ZIP/JAR 只列归档路径。路径以调用目录为基准，清单不包含自身、依赖文件和描述符。未自动删除旧产物。
- `tarsc --compat=tars2cpp --with-tars --dir=gen hello.tars` 与用同名链接调用相同。--compat 必须在首位。指定 --prefix 时默认只安装 tarsc，旧命令可用 --alias 单独选择。
- tars2cpp、tars2py、tars2python、tars2node、tars2java、tars2php、tars2c、tars2android、tars2cs、tars2oc 接受 --dir 和 --include。前三类 C++、Python、Node 入口也接受 --with-tars。tars2go 接受 -outdir、-include 和 -module，导入前缀为模块名与输出子目录的组合。C++ 的 --header=servant 等价于 --cpp_opt=header=servant，为依赖头文件添加 servant/ 前缀。Go 兼容模式下 -I 映射导入路径，-include 查找 IDL。Node 支持 --client、--server、--ts、--dts。PHP 配置由更新后的 Composer 入口读取。
- 12 个后端均有基础生成测试。C++、Go、Java、Rust 已在 macOS arm64 通过共享样例的 16 组 RPC。C++ 回调样例已通过。Go Echo 和 Python Hello 已通过[本机 RPC 测试](../test/compat/README.zh.md)。Node.js 和 TS 客户端、PHP TARS 与 TUP 已分别通过本机调用。其他后端未通过本轮完整互通验收。

[C#、Swift、Objective-C 和独立工具（预览）](other-tools.zh.md)

[迁移与回退（预览）](migration.zh.md)

## P8 离线发行包与旧命令

开发候选。维护者从编译器根目录执行 `bash build.sh dist`。在同一可信发行渠道提供 tarsc-sdk.tar.gz、tarsc-sdk.sha256、各平台 ZIP、锁文件、宿主机程序。校验整个 SDK 归档后再解包，其中包含构建时执行的 CMake 和 Node 脚本。普通用户升级到已经集成 SDK 的语言包后可保留原命令，无需设置环境变量。没有集成 SDK 的历史版本保持原行为。

以下命令在临时目录演示两种独立操作。第一种从已校验的 ZIP 组装 SDK，第二种安装固定版本的命令。安装时可以重复指定 --alias，可选名称为 tars2cpp、tars2go、tars2node、tars2c、tars2cs、tars2oc、tars2android、tars2case、tarsmerge、tars2py 和 tars2python。仅在新前缀安装。安装器遇到冲突会保留已有文件，撤销本次已创建的链接。卸载时检查记录、程序摘要及链接归属。

```bash
set -e
unset TARSC_EXECUTABLE TARSC_BIN
work=$(mktemp -d)
./dist/tarsc bundle --lock dist/tarsc.lock --assets dist --prefix "$work/project"
./dist/tarsc install --lock dist/tarsc.lock --assets dist --prefix "$work/local" \
    --alias tars2cpp --alias tars2node
"$work/local/bin/tars2cpp" --dir="$work/out" hello.tars
test -s "$work/out/hello.h"
./dist/tarsc uninstall --lock dist/tarsc.lock --prefix "$work/local"
```

维护者可直接将已验证的 SDK 归档解包到下表所列的发行目录，或把上例中的 `$work/project` 换成该目录。构建输入应是全新的发行副本。保留 tarsc-sdk 目录和程序执行权限，禁止覆盖旧 SDK。核对原命令和回退步骤后再发包。

| 项目 | tarsc-sdk 所在的父目录与使用方式 |
| --- | --- |
| Java、Rust | 对应仓库发行根目录。Gradle 和 Cargo 互通示例使用宿主程序。Java 的 tools/protoc、tools/tarsc-bin 和 Rust 的 protoc 已可从这些测试副本省略 |
| C++、Python | 各自源码发行根目录。原生 CMake 构建生成旧名工具。集成版 wheel 在 tars2py 入口后携带宿主机 tarsc 与锁。交叉编译另行验证目标平台工具 |
| Node、Web | 分别放在 @tars/nodetools-cli 包根目录和 web/rpc/proxy 下。新模板从已安装的 CLI 包解析，避免模板渲染破坏二进制。Web 保留两份 create.sh |
| PHP | phptars/tars2php 包根目录。保留 PHP 配置和 Composer 入口 |
| Go | 在 TarsGo 根目录运行 `go run tars/tools/tars2go/release/stage.go /path/to/tarsc-sdk /new/path/tars2go` 生成独立候选模块。Go 1.16+ 按平台嵌入单个程序，首次调用写入按摘要隔离的缓存。发布前检查第三方对旧 Go 子包的依赖 |

SDK 提供固定版本。设置覆盖路径时也必须与对应锁匹配。未匹配会报错。使用旧实现需恢复上一版完整 SDK 或包，取消环境变量只会恢复当前包的默认选择。独立安装的旧名链接没有项目锁选择逻辑。

## P9 用户安装和签名更新

`./tarsc install` 从当前程序离线安装到用户目录。将 `~/.tars/bin` 加到 PATH 后，使用 `tarsc list`、`tarsc use VERSION`、`tarsc rollback` 或 `tarsc uninstall`。Windows 使用 `%USERPROFILE%\.tars\bin`，全局入口使用 NTFS 目录联接。固定安装仍可指定 --prefix，默认旧前缀为 ~/.local。全局入口带有包含 tarsmerge 的六个兼容命令，固定安装按 --alias 创建。

七个宿主平台为 linux-amd64、linux-arm64、linux-armv7、darwin-amd64、darwin-arm64、windows-amd64 和 windows-arm64。开发包校验随包程序后使用 `share --lock FILE` 离线复用 ~/.tars/versions 下的锁定版本。TARSC_CACHE_DIR 可替换缓存根目录。显式执行 resolve 仍支持按锁下载，TARSC_OFFLINE=1 禁止下载及在线更新。

仅主动执行以下命令才查询发布源。全局更新保留旧版本。update-lock 会下载本机版本并替换指定锁文件，其他机器还需获取相应程序。CMake 3.19+、Gradle、Rust 互通示例、Node/Web 及 PHP 读取 SDK 旁的项目锁。Go 模块和 Python wheel 在打包时固定版本，更新它们需重新打包。

```bash
tarsc check-update
tarsc upgrade
tarsc install --version 2.1.0
tarsc update-lock --lock ./tarsc.lock
```

以上版本为示例。发布方通过可信渠道提供 Ed25519 公钥。构建时设置 TARSC_PUBLIC_KEY 可将 32 字节公钥的十六进制值嵌入程序，运行时同名变量可指定企业公钥。未配置密钥会拒绝在线更新。签名只在受控发布环境执行，私钥种子文件包含 32 字节的十六进制值。执行 `go run ./cmd/sign-lock dist/tarsc.lock < /secure/seed.hex` 生成原始签名 tarsc.lock.sig 并打印对应公钥，须与预置公钥核对。不要将私钥放入仓库或产物。

默认从 [CNB Maven](release.zh.md#cnb-maven-镜像) 的元数据中选取最高稳定版本，按版本下载锁、签名和 ZIP。私有镜像配置 TARSC_MIRROR，在根目录下提供 latest/{tarsc.lock,tarsc.lock.sig} 和 vVERSION/{tarsc.lock,tarsc.lock.sig,各平台 ZIP}。签名覆盖锁文件原始字节，锁中包含压缩包和程序的 SHA256。校验失败不会切换当前版本。

### 签名发布

推送正式版本标签将触发[自动发布](release.zh.md)。普通 PR 不发布。手动触发仍可为未发布的标签创建草稿。

当用户目录只读且内置程序与锁一致时，share 直接返回已校验的内置路径。若项目锁指定另一版本，请先将匹配的程序放入可用缓存。
