# C#、Swift、Objective-C 和独立工具（预览）

在 protoc 仓库根目录使用 P6 或更新的候选程序。将路径换成已校验的宿主机程序。不同模式使用单独的空目录，避免上次生成的代理文件参与编译。

```bash
export TARSC_EXECUTABLE=/absolute/path/to/tarsc
idl=test/compat/p6/Sample.tars
"$TARSC_EXECUTABLE" --csharp_out=gen/cs "$idl"
"$TARSC_EXECUTABLE" --swift_out=models_only:gen/swift "$idl"
"$TARSC_EXECUTABLE" --objc_out=models_only:gen/objc "$idl"
```

| 目标 | 新输出与本轮验证 | 兼容限制 |
| --- | --- | --- |
| C# | Demo 下生成 Sample.cs、TarsCodec.cs、EchoPrx.cs 和 EchoServant.cs。Mono 6.13.0、Roslyn 3.7.0 通过编解码与进程内同步、异步调用。同步接口保留 out，异步接口只返回方法结果 | 原生模式需提供调用函数，未验证网络 RPC。兼容模式 `--compat=tars2cs --dir=gen` 按类型生成 Com/QQ/Demo/*.cs，保留属性原名，依赖 Tup.Tars。支持 --base-package，接受 --with-servant 但不生成 RPC |
| Swift | Demo/DemoTypes.swift 使用 Foundation 和 Codable。Apple Swift 6.2.4 通过 JSON 往返 | 用 `--swift_out=codec_only:gen` 生成标量和字节向量的二进制编解码，链接 tup-swift 提供的 TarsKit。默认模式的 RPC 依赖仍待验证 |
| Objective-C | DemoSample.h 和 DemoSample.m 使用 NSObject，Apple Clang 17、ARC 和 Foundation 通过对象初始化及属性读写 | 默认代理仍为占位实现。使用 `--compat=tars2oc --dir=gen` 按类型生成 DemoMsg.h 和 DemoMsg.m，依赖 TarsObjectV2.h。支持 --arc、--nonamespace、--with-namespace=ZZ |

Apple 的 models_only 只生成数据模型。以下四个兼容入口只生成类型和编解码。安装别名后也可以直接执行同名命令。

```bash
for tool in tars2c tars2cs tars2oc tars2android; do
  "$TARSC_EXECUTABLE" --compat="$tool" --dir="gen/$tool" "$idl"
done
```

## 复测

在 protoc 根目录分别执行 `bash test/compat/p6/run.sh cs` 或 `bash test/compat/p6/run.sh apple`。C# 测试需要 mono 和 Roslyn csc，也可以设置 CSC_EXE 为 csc.exe 绝对路径。Apple 测试需要 swiftc、clang 和 macOS SDK。脚本在临时目录中编译运行 Sample.tars，并检查 test/example.tars。

运行 `bash test/compat/p6/run.sh all` 对照 Msg 样例的编码字节。需要同级 cpp、tup 仓库及 C 编译器。用 LEGACY_BIN 指定 tarsmerge 和 tars2case 所在目录。设置 ANDROID_TEST_CP 可通过 TarsJava 适配器验证 Android 编解码。

## Android 编解码

需要直连 RPC 时使用 `tarsc --android_out=client:gen Sample.tars` 或 `tars2android --client --dir=gen Sample.tars`。会额外生成 prx.Demo.EchoPrx，支持同步、Future 异步、Holder 输出参数和 context。无返回值且没有 out 参数的接口还生成单向方法。使用 TarsJava 的 tars-android 及 tars-codec 两个 JAR。旧 Agent 和回调可用 `--agent` 生成。客户端选项不支持第三方 extends-package。


`tarsc --android_out=gen Sample.tars` 与 `tarsc --compat=tars2android --dir=gen Sample.tars` 等价。安装别名后也可直接用 `tars2android`。默认即使 IDL 含 interface，也只生成数据类型和编解码，不生成 Agent、回调或服务端。默认保留模块大小写并使用 com.tars.tup.tars。依赖其他 IDL 时请同时将这些文件列为输入。请使用空输出目录，旧 Agent 文件不会自动删除。

默认包名可使用 TarsJava 的独立 tars-codec JAR，与 Java 和 Kotlin 共用编解码逻辑。完整 RPC 工程保留现有依赖，避免与 tars-common-api 重复引入。可选 `--android_out=runtime=tarsjava:gen` 直接使用 TarsJava 流和基类。此选项与 extends-package 互斥。默认省略等于缺省值的 optional 标量、枚举和字符串。需要显式发送时使用 `--check-default=false`。解码遇到缺失字段会恢复这些字段的 IDL 缺省值。

`--with-charset=GBK` 保留旧工具行为，报文编码由运行时流设置。兼容参数包括 `--base-package=org.example`、`--extends-package=com.tars`、`--not-force-array`、`--check-default=true`、`--with-JavaBeanRule` 和 `--include`。默认 vector 使用数组，启用列表模式后 vector<byte> 仍为 byte[]。新命令通过 `--android_opt=base-package=org.example,not-force-array=true` 传入选项。字符集由运行时流设置。模型保留旧版 equals、clone 和 hashCode 方法。

## 测试用例和 Protobuf 插件

`tars2case`、`tarsc case` 和 `tarsc --compat=tars2case` 共用 Go 解析器。默认每个操作写入一个 .case。使用 --json 输出 .case 和 .desc，使用 --web 输出每个接口的 JSON。Web 模式省略 --dir 时写到标准输出。--out 指定不带扩展名的文件名。不同接口有同名操作时请分别指定目录，避免后一个文件覆盖前一个。

兼容源码包仅提供可选的 pb2tarscpp，单独编译时需安装 Protobuf 和 libprotoc。

```sh
tarsc case --dir=cases Sample.tars
tarsc --compat=tars2case --json --dir=json Sample.tars
tars2case --web --dir=web --out=api Sample.tars
cmake -S compat/cpp -B build/compat -DTARS_PROTOBUF=ON
cmake --build build/compat --parallel 3
```

| 旧命令 | 处理方式 |
| --- | --- |
| `tars2c --dir=gen Sample.tars` | Go 版 `tarsc --c_out=gen Sample.tars` 生成 Sample.c 和 Sample.h。使用 Tars_c.h 和 Tars_c.c，支持 --header、--include 和 --check-default=false |
| `tars2android --dir=gen Sample.tars` | 使用 Go 版 tarsc 生成 Android Java 结构体、枚举、常量和 TUP 编解码。默认包为 prx.Demo。添加 `--client` 生成轻量 RPC 客户端，添加 `--agent` 生成旧版 TUP SDK 所需的 Agent 和回调 |
| `tars2case --json Sample.tars` 或 `tars2case --web Sample.tars` | Go 版 tarsc 生成压测、JSON 和 Web 用例 |
| `tarsmerge --out=merged.tars Box.tars` | P10 保留命令，内部使用 `tarsc merge --out=merged.tars Box.tars` |
| `tars2cs` 和 `tars2oc` | Go 版 tarsc 按类型生成编解码，分别依赖 Tup.Tars 和 TarsObjectV2.h。C# 默认使用 `--runtime=tup`，Objective-C 可用 `--header` 指定依赖头文件前缀。均不生成 RPC |
| `tools/tars2php` | 旧 Tars\Protocol 项目使用 `--runtime=protocol`，需自行接入代理传输。已有旧版 tars.php 的工程可用 `--tup` 生成 `*_wup.php`。Composer 与普通 CLI 均使用 phptars 的 `TARS_Struct`。普通模式将接口和代理写到同一文件，客户端需配置服务名 |
| `pb2tarscpp` | Protobuf 插件，原 .proto 流程不变 |
| `tars2cpp`、`tars2node` | 统一编译器别名 |
| `tools/tars2python` | 已移除旧 C++ 工具。Python wheel 仍提供 `tars2py` 和 `tars2python`，使用 tars.kernel。用 `--base-package` 生成限定导入。依赖 tars.__rpc 的项目使用 `--runtime=legacy` 并保留旧版 SDK |

[最小 IDL](../test/compat/p6/Sample.tars) · [复测脚本](../test/compat/p6/run.sh)
