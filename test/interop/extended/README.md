# TARS、TUP 和 JSON TCP RPC 互操作测试

在 protoc 根目录运行。各模式共用 [IDL](../complex.tars)、生成器和[调度脚本](../run_4x4.sh)。行是客户端，列是服务端。

```bash
./build.sh test-interop                                  # 4×4
./build.sh test-interop --extended                       # 8×8
./build.sh test-interop --kotlin                         # 5×5
./build.sh test-interop --extended --kotlin              # 9×9
./build.sh test-interop --extended --kotlin --android    # 10×9
```

| 参数 | 启用的目标 | 角色 |
| --- | --- | --- |
| 默认 | C++、Go、Rust、Java | 客户端和服务端 |
| --extended | 追加 Python、PHP、Node.js 和 TypeScript | 客户端和服务端 |
| --kotlin | 追加 Kotlin/JVM | 客户端和服务端 |
| --android | 追加 Android ART | 客户端 |
| --android-jvm | 在宿主 JVM 上用 tars-android 和 tars-codec 的真实 JAR 跑同一组调用，与 --android 互斥 | 客户端 |
| --protocols | 自动启用 --extended，追加 TUP 和 JSON | Python 和 Node.js 客户端 |

各选项可以组合使用。选择 Kotlin 会同时增加一行客户端和一列服务端，选择 Android 只增加一行客户端。每个方向执行 `tars_ping` 和 [全部 10 个业务方法](../INTEROP_PLAN.md)。各语言的输入和断言按绑定类型适配，以下是主要检查项。

- `echoScalars` 校验有符号、无符号整数、长整数、中文和二进制字段。
- `processBinaryAndVectors`、`transformNestedMaps` 检查字节反转、整数倍增、字符串前缀、结构体列表和嵌套映射。
- `processDeepStruct`、`computeWithOutParams` 校验三级结构、记录数和多个不同类型的 out 参数。Kotlin 与 Android 复用已有结果的 Holder，检查服务端覆盖旧列表。
- `routeByKey`、`batchAggregateCommon` 检查路由键回显、跨文件类型、最新时间戳和正常／部分成功的聚合状态。这里使用单个直连地址，不验证多实例路由分配。
- `handleEnumAndConst` 验证枚举输入、枚举返回、状态迁移、版本和服务名。分别验证 step 为零和正数的情况。
- `voidWithOutOnly` 验证无返回值时的多个 out 参数，检查文本和包含 00、7f、80、ff 的二进制串。新增客户端使用中文输入。
- `checkOptionalDefaults` 验证结构体中的布尔、整数、浮点、字符串和枚举。分别发送默认值、显式 false／零／空串和自定义值，断言服务端读取的值及业务返回码。线上是否省略缺省字段由[编解码矩阵](../../conformance/README.md)的字节比较另行验证。

## TUP 和 JSON 协议回归

使用当前源码重新构建各运行库，包括 TarsJava、Python 的 C++ 内核和 phptars。单独更新编译器无法替换已部署的 SDK。以下命令在 protoc 根目录运行。

```bash
./build.sh test-interop --protocols --kotlin --behavior --push
python3 -Bu test/compat/test_mixed.py --protocols
```

工作区根目录的 `bash scripts/test-compat.sh protocols` 用本地发布包和各仓库 HEAD 运行完整协议矩阵，需先准备下方列出的依赖。检查未提交的工作区变更时，直接运行上面的两条命令。

指定 `TARSPHP_LEGACY_DIR` 可额外使用该目录下的 `tars-client/src` 调用当前 PHP 服务，校验旧版客户端读取空串和负数字符串。根目录的 protocols 组从本地 Git 提取 189031f 用于这项检查。

第一条命令的 `--protocols` 自动启用 `--extended`，加载相邻的 nodejs/rpc 源码，运行 TARS v1 矩阵后复用同一批服务进程。第二条命令按兼容性测试环境准备独立旧编译器，在当前 SDK 上编译新旧 C++、Java 和 Rust 工程，交换客户端和服务端，并对两代服务端运行 Python 协议探针。

- Node 客户端使用 TUP v3 调用探活和十个方法。long_type=string 的输入和输出保持十进制字符串。
- JSON v5 中，Node.js 和 TypeScript 的 `--long-type=string` 使用十进制字符串表示 long。向它们发送超过 JS 安全整数范围的值时必须使用字符串。其他矩阵服务端使用整数形式的 JSON 数字，调用方需使用保留整数精度的解析器。测试同时校验 `sumOut` 的类型和精确值，并在 TARS 和 TUP v3 下检查嵌套 long。输入包括正负 9007199254740993。
- 设置 `TARS_LEGACY_PYTHON_BIN` 和 `TARS_LEGACY_PYTHON_PATH` 后，`--protocols` 还会生成旧版 Python 代理，用 Python 2.7 和 tup-python 逐个调用服务端并核对返回值及三个 out 参数。这些探针独立于主矩阵计数。准备环境见[兼容测试](../../compat/README.zh.md)。
- Python 探针核对版本、请求 ID、返回码、业务返回、out、嵌套字节和缺省值。Java、Kotlin、Node.js 和 TypeScript 接受 TUP v2。C++、Go、Rust、Python 和 PHP 返回可解码的 v2 错误包，状态码为 -1，随后继续处理 v3 和 JSON v5。
- JVM 使用原静态分发器。缺参必须报错。Java 另测 AsyncContext 的延迟回包。PHP JSON 同时保留空键和 tars_ret，void 不写返回键。PHP 测试使用 CLI 监听器，不包含 Swoole 生命周期。
- 生成的 PHP 代理首次构造时检查 -99 的真实编解码，拒绝会将其解为 157 的旧扩展。旧扩展即使使用 -fsigned-char 重编，也可能丢失省略字段的缺省值。请从工作区根目录执行 `bash protoc/test/compat/test_php.sh` 验证扩展能力，建议使用包含 445f565 的扩展和包含 f15c80e 的客户端。已生成的旧代理也需要升级客户端才能正确读取空串和负数字符串。

每种服务的协议结果在 `test/interop/.logs/protocols-语言.log`。协议用例独立于 v1 矩阵计数，失败会导致脚本退出。

## 服务端主动推送

追加 `--push` 验证每个方向的强类型推送及普通响应，使用本地新版 RPC 运行库。完整命令为 `./build.sh test-interop --extended --kotlin --android --behavior --push`。脚本从相邻的 nodejs/rpc 加载工作区实现，可用 NODE_RPC_ROOT 覆盖。请重新构建 Java 和 Android 依赖。详见 [Push Callback 使用与测试](../PUSH.md)。

## RPC 行为和协议演进

`--behavior` 可与任意矩阵组合。先跑普通调用，再用生成的 Go 代理对每种已启动的服务端运行六项检查。默认 4 个服务端共 24 项，加上 `--extended --kotlin` 后共 54 项。Android 只增加普通调用的客户端行。

```bash
./build.sh test-interop --behavior
./build.sh test-interop --extended --kotlin --behavior
./build.sh test-interop --extended --kotlin --android --behavior
```

| 场景 | 断言 |
| --- | --- |
| 业务负值与远端异常 | 业务返回 -99 且 iRet 为 0 时正常读取 out。将真实响应的 iRet 改为 -99 并保留成功包体时，代理必须返回错误码和描述，不能填充 out。 |
| 未知方法 | 新代理调用旧服务端不存在的 renamedEcho，核对请求 ID 和线上 iRet。Go 服务端当前返回 1 和 func mismatch，其余八种返回 -3。随后同连接正常调用。 |
| 超时与迟到 | 核对 350 ms 截止时间传到请求头。暂扣真实响应，要求客户端在 300 ms 至 2 s 内报超时。将迟到包和下一次响应合并发送，检查后续结果。 |
| 单向调用 | 转发前代理已返回，cPacketType 为 1。检查服务端执行标记恰好增加一次，随后正常请求收到匹配的响应，再观察 120 ms 无额外回包。PHP CLI 监听器依赖新版 phptars 的 decodeReqPacket 返回 cPacketType。 |
| 单连接并发 | 同一连接先收到 16 个不同请求 ID，再按请求的逆序交付响应，重复首个回包并拆写长度头。逐个核对业务返回和 out，再验证连接可用。 |
| 新旧 IDL | [新代理](../go/behavior/evolution.tars)调用旧服务端，检查 tag 5 改名、删除 tag 13、新增 tag 17 和 200、嵌套容器跳过及响应缺省值。 |

[本地测试](../go/behavior/)还检查新旧结构双向读写、未知枚举值保留、新增 required 和类型冲突报错、optional 默认值在线上省略及显式非默认值保留。Go 分发器须拒绝缺参、类型错误和未知方法，合法请求触发业务异常时只执行一次。只跑本地检查可执行 `bash test/interop/go/build.sh && (cd test/interop/go && GOWORK=off go test -v ./behavior)`，此时网络用例会跳过。

普通调用写入 `test/interop/.logs/matrix.tsv`，行为测试单独写入同目录的 `behavior.tsv` 和 `behavior.log`，三个本地测试只记入日志。任一检查失败时命令返回非零。TCP 转发器控制回包顺序和时机，验证 Go 客户端的处理能力。其他客户端的故障处理、服务端主动超时取消、历史 SDK 组合和 Swoole 生命周期需另测。Android 轻量客户端的并发乱序和断线测试另行执行。

## 环境

先按[兼容性测试说明](../../compat/README.zh.md)准备 C++ 静态库、Go、Rust、JDK 21 和 Java 运行库。扩展测试还需要以下依赖，路径请使用绝对路径。

```bash
# 需要已安装 TarsPython wheel 的 Python 3，以及带 sockets 和新版 phptars 的 64 位 PHP CLI
"${TARSPYTHON_BIN:-python3}" -c 'from tars.kernel import Application'
"${TARSPHP_BIN:-php}" -r 'exit(PHP_INT_SIZE === 8 && extension_loaded("sockets") && class_exists("TUPAPI") ? 0 : 1);'
export NODE_TEST_ROOT="$(mktemp -d)"
npm install --prefix "$NODE_TEST_ROOT" --ignore-scripts --no-audit --no-fund \
  @tars/rpc@2.0.17 @tars/stream@2.1.2 typescript@5.9.3 @types/node@20
./build.sh test-interop --extended
```

- Python 使用生成的 Proxy、Servant 和 TarsPython Application。可用 TARSPYTHON_BIN 指定解释器。
- PHP 使用生成的代理和接口注释、tars-client、tars-server 的 TARSProtocol 及 phptars。CLI 测试监听器用 stream_select 接收多条 TCP 连接。TARSPHP_BIN 指定解释器，TARSPHP_DIR 默认指向相邻的 php 仓库，需包含 tars-client 和 tars-server。请用当前 tars-extension 源码重新编译并加载 phptars，旧扩展处理数值向量时可能崩溃。另需使用修复空字符串解码的 tars-client，可单独执行 `php ../php/tars-client/tests/string_outputs.php` 回归。
- Node.js 和 TypeScript 分别生成客户端与服务端，使用 runtime=tars 和 long_type=string。TypeScript 独立执行 tsc --strict 后再运行。两者共用 @tars/rpc、@tars/stream 及测试断言。NODE_TEST_ROOT 默认为 protoc 根目录，可复用编解码测试准备的 npm 依赖。
- 四个新增服务默认监听 127.0.0.1 的 19105、19106、19107、19108 端口。可依次用 INTEROP_PYTHON_PORT、INTEROP_PHP_PORT、INTEROP_NODE_PORT、INTEROP_TYPESCRIPT_PORT 覆盖。测试通过本机直连，不需要注册中心。缺少依赖或端口已占用时命令会失败。

## Kotlin 双向调用和 Android 客户端

Kotlin 客户端和服务端共用同一次生成和编译的 Kotlin 绑定。[客户端](KotlinClient.kt)使用生成的代理和 TarsJava Communicator。[服务端](KotlinServer.kt)实现 ComplexServiceServant，使用生成的 ComplexServiceServantDispatcher，通过 TarsNativeServer 独立监听 127.0.0.1:19109。设置 INTEROP_KOTLIN_PORT 可以改端口。Java 和 Kotlin 共享 TarsJava 运行库，两者的绑定、业务实现和服务进程独立。

只验证 Kotlin 时，准备好默认 4×4 工具链和含 kotlin-stdlib 的 Java 类路径后，执行 `./build.sh test-interop --kotlin`。KOTLINC 默认取 PATH 中的 kotlinc，可指定编译器绝对路径。此模式不需要 Python wheel、PHP 扩展、Node.js 或 Android SDK。

Android 使用 Java 8 代理、tars-android 和 tars-codec，脚本通过 D8 生成 DEX，推送到选定的模拟器，用 app_process 运行后清理。模拟器通过 10.0.2.2 访问宿主机。请先启动模拟器，并按 adb devices 结果填写序列号。

```bash
(cd ../java && ./gradlew :examples:tars-native-server:installDist :tars-android:jar :tars-codec:jar)
export PATH="$ANDROID_HOME/build-tools/34.0.0:$ANDROID_HOME/platform-tools:$PATH"
export ANDROID_JAR="$ANDROID_HOME/platforms/android-34/android.jar"
export TARS_ANDROID_SERIAL=emulator-5554
./build.sh test-interop --extended --kotlin --android
```

可用 TARS_ANDROID_JAR 和 TARS_CODEC_JAR 覆盖两个运行库的路径。Android 验证环境为 API 34 ARM64 模拟器，未覆盖低版本真机、APK 打包和 R8。

## 查看结果

每次运行重写 `test/interop/.logs/matrix.tsv`。扩展报告列出客户端、服务端、结果、耗时和 profile。每个方向必须同时满足进程退出码为零和目标地址对应的成功标记。单个方向的日志例如 `client-java-to-php.log`，服务端日志例如 `php-server.log`，编译器版本与 SHA-256 见 `compiler.log`。protoc 的编译器兼容性 CI 使用默认 4×4 命令。Tars 根仓库的 Cross-language RPC 工作流使用锁定的 SDK 提交执行完整矩阵。

## Tars 根仓库的完整矩阵

在 Tars 根仓库按 `.github/workflows/rpc-interop.yml` 构建依赖后，执行 `bash scripts/test-rpc-interop.sh`。该脚本组合使用 `--protocols --push --behavior --kotlin --android-jvm`，核对 90 个调用方向、推送和 54 项行为结果。Android 在宿主 JVM 上只作为客户端，PHP 使用 CLI 监听器。

如果 C++ 和 Python 共用开启标准智能指针的 SDK，设置 `TARSCPP_INSTALL` 及 `TARS_STD_SHARED_PTR=ON`，确保 C++ 测试程序与库使用相同的 ABI。设置 `INTEROP_GRADLE_HOME` 为 TarsJava Wrapper 下载的 Gradle 目录可复用其中的 Kotlin 编译器，运行时使用 Java 示例安装目录的依赖。推荐 JDK 21，可用 `KOTLIN_JAVA` 单独指定编译器的 Java 可执行文件。
