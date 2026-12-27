# 统一编译器兼容性基线

[English](README.md) · [互通用例](../interop/INTEROP_PLAN.md) · [CI 配置](../../.github/workflows/compat.yml)

从 Tars 根目录运行。参考仓库和提交见 [runtimes.lock](runtimes.lock)，每行依次是相对目录、GitHub 仓库和提交。首次复现建议按 CI 的检出步骤在空目录准备同级的 protoc、cpp、go、rust、java、tup 和嵌套的 cpp/servant/protocol。不要在已有用户改动的工作树里强制切换版本。

准备 Bash、Python 3.9+、Go 1.25、CMake、C++17、稳定版 Rust/Cargo 和 JDK 21。将 JAVA_HOME 指向 JDK。首次运行需获取依赖，当前 CI 目标为 macOS。

```bash
cmake -S cpp -B cpp/build -DONLY_LIB=ON -DCMAKE_BUILD_TYPE=Release \
  -DTARS_MYSQL=OFF -DTARS_SSL=OFF -DTARS_GZIP=OFF
cmake --build cpp/build --target tarsservant --parallel 3
(cd java && ./gradlew :examples:tars-native-server:installDist)
(cd protoc && go test ./... && bash test/compat/test-env.sh)
export TARSC_EXECUTABLE="$(mktemp -d)/tarsc"
(cd protoc && go build -trimpath -o "$TARSC_EXECUTABLE" ./cmd/tarsc)
python3 protoc/test/compat/baseline.py --compiler "$TARSC_EXECUTABLE"
bash protoc/test/compat/test_cpp.sh
bash protoc/test/interop/run_4x4.sh
```

- 验证已有程序时跳过构建编译器的两行，直接将 TARSC_EXECUTABLE 设为绝对路径。互通脚本也接受 TARSC_BIN。两者冲突或路径无效时直接失败，均未设置时只构建一次。Go 互通端和旧版对照工具仍需 Go。
- 基线脚本核对 Git 提交，纯源码归档标为未核验。可用 --workspace 指定独立参考目录，--cpp-tool 指定对应提交构建的旧 tars2cpp。
- 互通脚本优先使用 TARSCPP_INSTALL 指定的 SDK，否则使用 TARSCPP_DIR 下的构建目录。TARSCPP_SSL_LIBDIR 可指定 OpenSSL 静态库目录。TARSJAVA_CP 可覆盖 TARSJAVA_DIR 下的 installDist 类路径。使用绝对路径，预留本机 19101–19104 和 19202 端口。缓存齐全后可设置 CARGO_NET_OFFLINE=true 并为 Gradle 增加 --offline。
- 检查 test/compat/.logs/baseline.json 中的版本、命令、退出码、IDL 和输出摘要。Rust 新增类型化推送回调，严格校验[新旧文件的 SHA-256](rust-push-sha256.json)。Rust 枚举未指定默认值时使用零值。58 个 Java 文件均新增来源标记，其中 8 个还有 BIN-15 和 BIN-18 的可选字段变更。全部严格校验[新旧文件的 SHA-256](java-optional-sha256.json)。[十四目标编解码测试](../conformance/README.md)另行验证线上字节。C++ 要求文件路径相同，发现 [已知差异](cpp-known-gaps.json) 之外的新缺失声明会失败。比对 cpp.diff 和声明快照，修复后同步缩减差异表。文本扫描无法完整证明签名、ABI 和回调兼容。
- 检查 test/interop/.logs/ 下的 compiler.log、构建日志、各组合日志和 matrix.tsv。每组必须退出码为零且输出目标地址对应的成功标记。要求 16 个不同组合通过且总脚本退出码为零。下一次运行前归档结果。此矩阵仅覆盖共享测试协议。

## 真实项目离线复测

在 protoc 根目录执行以下命令。相邻的 java 和 rust 需要包含 P2 改动。预先准备 JDK 21、Bash、Gradle Wrapper 及依赖缓存、Rust 和 Cargo 依赖缓存。此测试独立于 P0 固定版本，覆盖 Java Core 生成与编译、三种 Gradle 模式、Kotlin 本地 RPC、Rust 构建、增量跳过和无效路径。可从 PATH 移除 Go 后运行。

```bash
set -e
compiler=$(./dist/tarsc resolve --lock dist/tarsc.lock --assets dist)
export TARSC_EXECUTABLE="$compiler"
bash test/compat/test_projects.sh
```

## C++ 生成器和 SDK

`test_cpp.sh` 在旧版 SDK 上编译全部 22 个候选头文件，并对新旧工具分别运行同一份 ConfigF 回调测试。使用原版 `TARS2CPP_REFERENCE` 作对照。当前声明缺失允许列表为空。检查解码错误、响应上下文、Promise、协程回调、key 排序及代理调用签名。

在包含新 CMake 适配的 TarsCpp 副本中单独构建 SDK。使用全新目录，按上面的步骤关闭 SSL、MySQL 和 gzip，额外指定 `-DTARSC_EXECUTABLE="$TARSC_EXECUTABLE" -DCMAKE_INSTALL_PREFIX="$prefix"`。在工作区根目录执行以下命令。务必用 DESTDIR 隔离安装，旧版 TarsProtocol 会向安装前缀之外的固定路径写出协议文件。
```bash
set -e
cmake --build cpp/build --target tarsservant FRAMEWORK-PROTOCOL --parallel 3
stage=$(mktemp -d)
for part in util servant tools/tars2cpp; do
    DESTDIR="$stage" cmake --install "cpp/build/$part"
done
mv "$stage$prefix" "$stage/sdk moved"
TARSCPP_INSTALL="$stage/sdk moved" bash protoc/test/compat/test_cpp_sdk.sh
```

## P4 Go 和 Python 本机复测

从工作区根目录运行。需要已更新的 go 和 python 子仓库、protoc/dist 候选包、Python 开发头文件，以及启用 TARS_STD_SHARED_PTR=ON 的 P3 TarsCpp SDK。将 TARSCPP_INSTALL 指向含 makefile/tars-tools.cmake 的 SDK 根目录。首次构建可能需要下载 pybind11 和 Go 依赖。

```bash
set -e
: "${TARSCPP_INSTALL:?Set the absolute path to the shared-pointer SDK}"
work=$(mktemp -d)
unset TARSC_BIN
compiler=$(protoc/dist/tarsc resolve --lock protoc/dist/tarsc.lock --assets protoc/dist)
export TARSC_EXECUTABLE="$compiler"
python3 -m venv "$work/venv"
source "$work/venv/bin/activate"
python -m pip install setuptools wheel
cmake -S python -B "$work/build" -DPython3_EXECUTABLE="$VIRTUAL_ENV/bin/python" \
  -DTARS_INSTALL_PATH:PATH="$TARSCPP_INSTALL" -DTARS_MYSQL=OFF -DTARSC_EXECUTABLE="$compiler"
cmake --build "$work/build" --target whl --parallel 4
python -m pip install "$work/build"/release/content/*.whl
python protoc/test/compat/test_go_python.py
```

脚本在临时目录安装启动器，对比 Make 和 go generate 输出，再运行 Go Echo 与 Python Hello 同步、异步和异常调用。临时示例使用本地 TarsGo，并移除 Tars2Go 未用的两个 protobuf 依赖。还可取消 TARSC_EXECUTABLE 后在 HelloServer 副本里执行 `tars2python --dir=Test Hello.tars`，验证 wheel 内置工具。

## P5 Node、Web 和 PHP 复测

从工作区根目录执行，使用同一批候选包对应平台的工具。需要更新后的 web、nodejs/nodetools-cli、nodejs/rpc、php 及其嵌套仓库。两项测试可独立运行。PHP 测试需要 Composer、PHP CLI、pcntl、sockets 和 phptars，本轮使用 Linux arm64 PHP 8.2，编译扩展时加入 -fsigned-char。使用仓库提供的 TARSProtocol 和示例实现，通过本机 TCP 验证 TARS 与 TUP，未启动 Swoole。Node 测试在 macOS arm64 验证两个代理脚本、手写文件保留、脚手架、TS 类型和两种客户端调用。

```sh
set -e
compiler=$(protoc/dist/tarsc resolve --lock protoc/dist/tarsc.lock --assets protoc/dist)
export TARSC_EXECUTABLE="$compiler"
export NODE_TEST_ROOT=$(mktemp -d)
npm install --prefix "$NODE_TEST_ROOT" --ignore-scripts --no-audit --no-fund @tars/rpc@2.0.17 @tars/stream@2.1.2 typescript@5.9.3 @types/node@20
python3 -B protoc/test/compat/test_node.py
sh protoc/test/compat/test_php.sh
```

## P6

[C#、Swift、Objective-C 和独立工具（预览）](../../docs/other-tools.zh.md) · [Sample.tars](p6/Sample.tars) · [run.sh](p6/run.sh)

## P7 新旧工具和跨语言调用

[结果和限制](../../docs/release-notes.zh.md) · [迁移与回退](../../docs/migration.zh.md)

从工作区根目录分组运行。沿用本页基线、P4 虚拟环境和 P5 npm 前缀。TARSC_EXECUTABLE 使用当前宿主机已校验的绝对路径。LEGACY_TARS2PY 指向未指定候选工具时编译的旧生成器，需提前设置。C++ 和 Node 也应使用旧工具，不能指向候选程序别名。PHP 在装有扩展的环境单独运行最后一组，Go 程序须为相同平台。

```bash
set -e
unset TARSC_BIN
export LEGACY_TARS2CPP="$PWD/cpp/build/bin/tars2cpp"
python3 -B protoc/test/compat/test_mixed.py

export P7_MIXED=1
export LEGACY_TARS2PY="${LEGACY_TARS2PY:?Set the original tars2py path}"
python -B protoc/test/compat/test_go_python.py
export LEGACY_TARS2NODE="$PWD/cpp/build/bin/tars2node"
python -B protoc/test/compat/test_node.py
python -B protoc/test/compat/test_peers.py

export GO_PEER_DIR="$(mktemp -d)/peer"
python3 -B protoc/test/compat/test_peers.py --build-go "$GO_PEER_DIR"
P7_MIXED=1 sh protoc/test/compat/test_php.sh
```

使用两套不同的可信程序包，在临时目录离线安装、切换并恢复，比较摘要和 hello.h，再跑 C++ 双向调用。沿用本页 C++ 环境，第二个参数默认使用 protoc/dist。

```bash
bash protoc/test/compat/test_rollback.sh "$PREVIOUS_DIST" protoc/dist
```

## P8 离线发行副本

[分发说明](../../docs/distribution.zh.md) · [Java 和 Rust 测试](test_sdk_defaults.py)

从工作区根目录执行。Java 和 Rust 旧编译器及样例从 runtimes.lock 的 Git 提交提取。浅克隆若缺少对象，请在独立参考目录获取锁定提交，并将 TARSC_REFERENCE_ROOT 指向包含 java 和 rust 的目录。源码归档本身无法充当这两个参考仓库。C++ 使用锁定版本独立构建的旧工具。

以下各组按宿主机分别执行。先完成前文 Gradle、Cargo 离线依赖准备和 P5 npm 前缀安装。Go 和 Python 组需激活安装了随包编译器的新版 wheel 的虚拟环境，PHP 组使用 Linux PHP 运行环境。测试中的显式路径供直接命令对照使用，脚手架、Web、PHP 的 SDK 测试会清空覆盖变量。

```bash
set -e
unset TARSC_EXECUTABLE TARSC_BIN P7_MIXED
work=$(mktemp -d)
python3 -B protoc/test/compat/test_sdk_defaults.py protoc/dist
protoc/dist/tarsc bundle --lock protoc/dist/tarsc.lock --assets protoc/dist --prefix "$work"
export TARSC_TEST_SDK="$work/tarsc-sdk"
go run go/tars/tools/tars2go/release/stage.go "$TARSC_TEST_SDK" "$work/tars2go"
TARSC_CACHE_DIR="$work/cache" TARSC_TEST_GO_MODULE="$work/tars2go" python -B protoc/test/compat/test_go_python.py

compiler=$(protoc/dist/tarsc resolve --lock protoc/dist/tarsc.lock --assets protoc/dist)
export TARSC_EXECUTABLE="$compiler"
python3 -B protoc/test/compat/test_node.py
sh protoc/test/compat/test_php.sh
```

## 旧项目调用方

从工作区根目录运行。可按语言选择测试，缺少所选依赖时会失败。需要 Node.js 22、Python 3、PHP CLI、.NET 8，以及前述 Java 和 Rust 环境。设置 ANDROID_CODEC_JAR 为 tars-codec 的绝对路径可改用独立编解码库。Python、PHP 和 C# 使用旧 SDK 接口替身，验证调用签名和本地行为。C++ 的旧服务实现和 JSON 分发由 test_cpp.sh 链接 TarsCpp 验证。

```bash
export NODE_TEST_ROOT="$(mktemp -d)"
npm install --prefix "$NODE_TEST_ROOT" --ignore-scripts --no-audit --no-fund @tars/rpc@2.0.17 @tars/stream@2.1.2 typescript@5.9.3 @types/node@20
bash protoc/test/compat/test_historical.sh node python php csharp
bash protoc/test/compat/test_historical.sh android rust
```

从工作区根目录执行 `bash protoc/test/compat/test_p2.sh`，也可指定 `java kotlin go c` 中的部分语言。Java 和 Android 对照空串、枚举、缺失字段和实际字节。Kotlin 编译客户端、服务端及模型并执行调用方。Go 检查复用对象，C 检查同名枚举和头文件顺序。Kotlin 默认使用前述 TarsJava Gradle 包中的编译器，可用 KOTLIN_COMPILER_LIB 指定 Gradle 的 lib 目录，KOTLIN_JAVA 指定启动编译器的 java 可执行文件。

## 原版 SDK 布局与候选包

从工作区根目录运行。设置 `LEGACY_BIN` 为独立旧工具所在目录，`NODE_TEST_ROOT` 沿用上面的 npm 环境。布局测试对比 Android、C#、Python、PHP 的 23 组相对路径。候选包测试在临时目录替换启动器副本的锁文件，分别安装和校验 Go、Web 的缓存，执行 Make、go generate、Web 代理脚本和 npm 模板，编译旧调用方并发起 RPC。CI 使用 [固定的项目版本](launchers.lock)。

```bash
(cd protoc && bash build.sh dist)
bash protoc/test/compat/test_candidate_launchers.sh "$PWD/protoc/dist"
export TARSC_EXECUTABLE="$PWD/protoc/dist/$(go env GOOS)-$(go env GOARCH)/tarsc"
python3 protoc/test/compat/test_sdk_layout.py
bash protoc/test/compat/test_legacy_sdk.sh csharp

# 隔离环境需要 Python 2.7、enum34 和 PHP 7.4
sdk=$(mktemp -d)/sdk
bash tup/export-legacy.sh "$sdk"
export TARS_LEGACY_PYTHON_BIN=python2.7 TARS_LEGACY_PYTHON_PATH="$sdk/tup-python"
export TARS_LEGACY_PHP_BIN=php7.4 TARS_LEGACY_PHP_PATH="$sdk/tup-php"
bash protoc/test/compat/test_legacy_sdk.sh python php
bash protoc/test/interop/run_4x4.sh --protocols --kotlin --android-jvm --behavior --push
```

最后一项还需要[矩阵运行库](../interop/extended/README.md)。旧版 Python 代理逐个调用真实服务。旧版 PHP 只生成模型，测试编解码。C# 默认使用 .NET 8、真实 Tup.Tars 源码及 Wup 命名空间别名。提供原版程序集绝对路径 `WUP_SDK_DLL` 可直接测试旧库。设置 `ANDROID_AGENT_CP` 后用 `bash protoc/test/compat/test_legacy_sdk.sh android` 编译原版 Agent 调用方。Android JVM 和 ART 矩阵使用新版轻量客户端。
