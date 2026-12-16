# TARS 编解码一致性测试

在 protoc 根目录执行。默认测试 C++、Go、Java、Rust、Python、PHP、Node.js、TypeScript、Kotlin、C、C#、Objective-C、Android 和 Swift，共 196 个编解码方向。Go 调度器只构建所选语言的适配器，编解码测试无需启动服务。仅测 C++ 与 Go 时仍可使用 `./build.sh test-codec --langs=cpp,go`。

完整矩阵需要 Go、C++17 编译器、JDK 21、Rust/Cargo、Node.js、npm、Kotlin/JVM 编译器、安装了 TarsPython wheel 的 Python 3、加载新版 phptars 的 64 位 PHP CLI、下文列出的 C、C#、Objective-C 和 Swift 工具链，以及相邻的 cpp、go、java、rust、tup 仓库。将 JAVA_HOME 指向 JDK 21。首次运行先构建 Java 运行库，Cargo 会按 [RPC 锁文件](../interop/rust/Cargo.lock) 准备依赖。C++ 只需要头文件。

```bash
(cd ../java && ./gradlew :examples:tars-native-server:installDist)
export NODE_TEST_ROOT="$(mktemp -d)"
npm install --prefix "$NODE_TEST_ROOT" --ignore-scripts --no-audit --no-fund @tars/rpc@2.0.17 @tars/stream@2.1.2 typescript@5.9.3 @types/node@20
"${KOTLINC:-kotlinc}" -version
"${TARSPYTHON_BIN:-python3}" -c 'from tars.core import tarscore, tarsconst'
"${TARSPHP_BIN:-php}" -r 'exit(PHP_INT_SIZE === 8 && class_exists("TUPAPI") ? 0 : 1);'
```

```bash
./build.sh test-codec
./build.sh test-codec --langs=android,swift
./build.sh test-codec --langs=c,csharp,objc
./build.sh test-codec --case=BIN-15
./build.sh test-codec --langs=node,typescript,kotlin --case=BIN-04
./build.sh test-codec --langs=python,php
./build.sh test-codec --langs=cpp,go,java,rust
./build.sh test-codec --langs=java,rust --case=BIN-18
./build.sh test-codec --case=BIN-18 --langs=go --go-classic
./build.sh test-codec --priority=P0 --langs=cpp,go
go run ./test/conformance/runner --langs=cpp,go
```

- `test-codec` 自动加 `--matrix`，包含所有选定目标的自测和互测。直接执行 runner 默认只跑标准样本。可用 `--matrix=false` 关闭互测。
- `--jobs` 控制同时运行的样本数，默认 4。资源有限时可设为 1。连续解码序列始终按顺序执行。
- `--case` 选一组，`--langs` 选一个或多个目标。未支持语言、没有已实现样本的筛选、编译失败、超时或断言失败均返回非零。筛选只作用于已实现的样本，不代表完成了 [cases.csv](cases.csv) 中该组的所有边界。
- 默认从当前源码构建临时 tarsc。设 `TARSC_EXECUTABLE` 为可执行文件的绝对路径可以复测指定版本。Go 默认走 `--go_out`，指定 `--go-classic` 改用 `--compat=tars2go`。Go 和 Java 使用方需要重新生成绑定才能获得缺省值修复。
- 默认使用 `../cpp` 和 `../go`。可通过 `TARSCPP_DIR`、`TARSGO_DIR` 和 `CXX` 覆盖。如果设置 `TARSCPP_INSTALL`，优先使用其 include 目录。
- Java 默认使用 `../java/examples/tars-native-server/build/install/tars-native-server/lib/*`。用 `TARSJAVA_DIR` 更换源码目录，或用 `TARSJAVA_CP` 指定完整类路径。优先从 `JAVA_HOME/bin` 选择 javac 和 java。
- Rust 默认使用 `../rust`，可用 `TARSRUST_DIR` 更换源码目录。依赖缓存就绪后可设 `CARGO_NET_OFFLINE=true`。请对上述路径使用绝对路径。
- Python 默认使用 python3，可通过 `TARSPYTHON_BIN` 指向虚拟环境的 Python。安装与构建步骤见 [P4 复测](../compat/README.zh.md#p4-go-和-python-本机复测)。
- PHP 默认使用 php，可通过 `TARSPHP_BIN` 覆盖。需要编译并加载支持字段 default 元数据的 phptars，Linux ARM64 编译时加入 `-fsigned-char`。已验证 PHP 8.2。更新扩展后仍需使用新版 tarsc 重新生成绑定。只有旧扩展时，BIN-15 和 BIN-18 应当失败。
- `./build.sh test` 执行 Go 单元测试。`./build.sh test-interop` 启动独立的四语言 RPC 矩阵。`./build.sh test-all` 依次运行单元、编解码和 RPC 测试。RPC 需要匹配宿主架构的 TarsCpp 库、Rust/Cargo、JDK 21 和 Java 运行库，详见[编译准备](../compat/README.zh.md)。原打包命令仍接受输出目录，如 `./build.sh dist`。若目录名与测试命令重名，使用显式相对路径，如 `./build.sh ./test-codec`。

## Node.js、TypeScript 和 Kotlin

- `NODE_TEST_ROOT` 是 npm 安装前缀，默认使用 protoc 根目录。两种 JS 目标各自生成独立文件。TypeScript 在严格模式下通过 tsc 编译后执行。它们共享 @tars/stream 与 @tars/rpc。测试使用 `runtime=tars`，未覆盖默认的 @aspect 路径。
- Kotlin 通过 `--kotlin_out` 生成，用 `KOTLINC` 指定编译器路径，默认使用 PATH 中的 kotlinc。与 Java 共用 TarsJava 的类路径，需包含 kotlin-stdlib。已验证 Kotlin 2.2.20。类名 Boolean 与内置类型同名的场景由 fields.tars 覆盖。
- BIN-04 包含有符号 64 位上下限、±2⁵³ 及其两侧和压缩整数 127。JS 与 TS 通过以下配置将结构体中的直接 long 字段表示为十进制字符串。输入应从源头保留字符串，精度已丢失的 Number 无法恢复。未设置 long_type 时仍用 number。容器元素、RPC 方法的独立参数和返回值暂未纳入这项精度保证。

```bash
go run ./cmd/tarsc --node_out=runtime=tars,long_type=string:gen/js \
  --typescript_out=runtime=tars,long_type=string:gen/ts test/conformance/fields.tars
```

旧 `--compat=tars2node` 对未声明缺省值的布尔字段沿用 true 初值，并显式发送该值，防止按 false 缺省的接收端误读。新 `runtime=tars` 对未声明缺省值的可选布尔字段使用 false。跨版本项目建议在 IDL 中明确布尔缺省值。

## C、C# 和 Objective-C

这三个兼容入口只生成编解码代码，网络 RPC 均为 N/A。默认从 `../tup` 编译运行库，可用 `TARSTUP_DIR` 指定绝对路径。完整矩阵需要 macOS，其他平台可通过 `--langs` 选择具备依赖的目标。

| 目标 | 生成入口 | 运行环境 |
| --- | --- | --- |
| c | `--c_out`，对应 tars2c | C99 编译器，默认 cc，可设置 CC。链接 tup-c |
| csharp | `--csharp_out` 配合 `--csharp_opt=compat=tars2cs` | Tup.Tars、Mono 和 Roslyn。默认调用 csc，也可设置 CSC_EXE 指向 csc.exe |
| objc | `--objc_out` 配合 `--objc_opt=compat=tars2oc` | macOS、Clang、Foundation 和 TarsObjectV2，手动内存管理 |

升级时重新生成绑定并同步更新 tup 运行库。C# 的 `vector<byte>` 属性仍为 `List<byte>`，读取兼容旧 LIST，写入 SIMPLE_LIST。Objective-C 运行库使用生成类提供的缺省值表，并按 IEEE 754 位模式写入浮点数。旧版写入时丢失的小数无法从报文恢复。

## Android 和 Swift

默认保留完整 TarsJava 类路径，Android 使用 `--android_out=runtime=tarsjava:gen` 在 JVM 上执行。设置 `TARS_CODEC_JAR` 后三个目标都改用同一独立 JAR，Android 使用默认 com.tars.tup.tars 包名，Kotlin 另外需要 `KOTLIN_STDLIB`。独立 JAR 与完整 TarsJava 不混用。

```bash
(cd ../java && ./gradlew :tars-codec:build)
export TARS_CODEC_JAR="$PWD/../java/tars-codec/build/libs/tars-codec-2.0.0.jar"
export KOTLIN_STDLIB="$KOTLIN_HOME/lib/kotlin-stdlib.jar"
./build.sh test-codec --langs=java,kotlin,android
```

要在 ART 上运行 Android 适配器，先启动模拟器并通过 `adb devices` 确认序列号。以下示例使用 Android 34。调度器用 D8 生成最低 API 21 的 DEX，在指定设备的 /data/local/tmp 写入临时 JAR，用 app_process 执行，完成后删除该文件。Java 和 Kotlin 仍在宿主 JVM 上运行。

```bash
export PATH="$ANDROID_HOME/platform-tools:$ANDROID_HOME/build-tools/34.0.0:$PATH"
export ANDROID_JAR="$ANDROID_HOME/platforms/android-34/android.jar"
export TARS_ANDROID_SERIAL=emulator-5554
./build.sh test-codec --langs=java,kotlin,android
# 省略 --langs 可在相同环境下运行 14×14
unset TARS_ANDROID_SERIAL TARS_CODEC_JAR
```

已在 API 34 ARM64 模拟器验证。API 21 实际运行、真机、APK 打包和 R8 仍需另测。

- Swift 用 `--swift_out=codec_only:gen` 按 IDL 文件名生成结构体。需要 Swift 5.7 以上的 swiftc，调度器从 `$TARSTUP_DIR/tup-swift` 构建 TarsKit，默认使用同级 tup 仓库。可独立运行 `swift test --package-path ../tup/tup-swift`。当前支持标量、UTF-8 字符串和 vector<byte>。其他容器和嵌套类型待扩展。
- 两个入口均只测二进制编解码。旧报文显式发送的缺省值可读，重编码省略。运行 `./build.sh test-codec --langs=android,swift --case=BIN-18` 验证连续解码。

## 当前覆盖

当前 34 条样本覆盖 11 组中的部分输入。27 条单字段样本使用 [fields.tars](fields.tars) 的必选字段，保证零和空串也有线上字节。另有 [optional.tars](optional.tars) 的 5 条普通样本、1 条历史输入和 1 条连续解码序列。详见[单字段向量](seed-vectors.json)和[可选字段向量](optional-vectors.json)。

调度器在临时目录生成并编译真实绑定。每个适配器独立从指定值编码，与人工样本逐字节比较。读取样本时先比较字段值，再重编码对照标准字节。矩阵把发送端的实际输出以十六进制无损交给接收端，不会用标准字节替换实际输出。每次调用独立启动适配器，BIN-18 的两条输入在同一进程依次读取。C++、Go、Java、Kotlin、Python、C、C#、Objective-C、Android 和 Swift 复用同一对象或结构体变量。Node.js 和 TypeScript 逐次调用生成类的 create 方法，每次返回新对象。PHP 复用结构描述对象，TUPAPI 每次返回新的字段数组。为使用 putStruct/getStruct，适配器对外层 tag 0 的 StructBegin 和 StructEnd 做校验和拆装，内部字段字节原样传递。Rust 的裸结构接口 `TarsStruct::read_from` 每次返回新值，这里检查连续解码和最终重编码，不覆盖嵌套对象的 `decode_into`。历史显式缺省报文只作为解码输入。失败日志包含用例、方向、参数、期望字节和实际输出。

十四个目标共 952 项基线检查和 196 × 33 = 6468 项交叉检查。BIN-18 先读 count=1，再读缺失 count 的报文，必须恢复 0，重编码得到 `0c4c`。旧生成代码若残留 count=1，需要更新编译器并重新生成。

当前仓库 CI 的锁定环境包含 C++、Go、Java、Rust，显式执行这四种语言的 4×4 矩阵。十四目标验证需另备上述 Python、PHP、Node.js、TypeScript、Kotlin 以及 C、C#、Objective-C、Android 和 Swift 环境，缺少依赖时默认命令会报错。
