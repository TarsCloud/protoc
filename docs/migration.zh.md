# 从项目自带工具迁移到共享 tarsc

[English](migration.md) · [安装、校验与离线缓存](distribution.zh.md) · [发布说明草案](release-notes.zh.md) · [变更日志](../CHANGELOG.zh.md)

P10 开发副本默认使用随包的 2.0.0-dev。已发布的旧版本保持原行为。保留原锁文件、SDK、wheel、生成物和对应版本的说明。

## 在隔离目录试用

在编译器仓库根目录准备同一批可信的 dist/tarsc.lock、宿主机 ZIP 和解压出的 dist/tarsc。维护者可先执行 `bash build.sh dist`。有预编译包的项目无需构建 Go 源码。固定前缀安装默认只安装 tarsc，可用 --alias 显式添加已支持的旧命令，旧命令由项目入口或显式兼容参数提供。

```bash
set -e
unset TARSC_BIN TARSC_EXECUTABLE
compiler=$(TARSC_OFFLINE=1 ./dist/tarsc resolve --lock dist/tarsc.lock --assets dist)
export TARSC_EXECUTABLE="$compiler"
out=$(mktemp -d)
"$compiler" --version
"$compiler" --compat=tars2cpp --with-tars --dir="$out" hello.tars
test -s "$out/hello.h"
```

## 对照旧项目

下表中 `tarsc` 指上一步的 `"$compiler"`。在各项目原 IDL 目录执行，先复制项目，使用空输出目录。直接传环境变量的构建入口依赖调用方预先校验二进制。

| 原入口 | 候选入口与输出 | 核对项 |
| --- | --- | --- |
| tars2cpp --dir=gen hello.tars | tarsc --compat=tars2cpp --dir=gen hello.tars | 包含 gen/hello.h。CMake 在新构建目录传 -DTARSC_EXECUTABLE，按原项目保留 --header 和 --with-tars |
| Java Gradle、Rust Cargo | 导出 TARSC_EXECUTABLE，重跑原任务 | 保留包名前缀、Gradle 生成源码目录和 Rust OUT_DIR。Kotlin 沿用 JVM 工程接入方式 |
| tars2go -module EchoTestServer -outdir tars-protocol EchoTest.tars | 原命令使用已更新的启动器，或在参数前加 tarsc --compat=tars2go 取代 tars2go | 导入 EchoTestServer/tars-protocol/StressTest。兼容模式用 -include 搜索 IDL，-I 用于导入映射 |
| Python wheel 中的 tars2py 或 tars2python --dir=Test Hello.tars | tarsc --compat=tars2py --dir=Test Hello.tars | 从 Test.Hello 导入 HelloProxy。原生 --python_out=. 自动添加模块目录 |
| tars2node --client NodeTars.tars | tarsc --compat=tars2node --client NodeTars.tars | 加 --ts 生成 NodeTarsProxy.ts，默认生成 .js。服务端使用 --server，保留手写 Imp。新模板运行 npm run generate |
| tars2node --ts --web Models.tars | tarsc --compat=tars2node --ts --web Models.tars | 生成 ModelsTars.ts，包含类、枚举和常量。也可用 `tarsc --ts_out=. --web Models.tars` 或 `--ts_opt=web=true`。数组和 Map 使用原生类型，不依赖 Tars 运行库。用 --r 递归生成依赖模型，勿与 --client 或 --server 混用。 |
| php tars2php.php tars.proto.php | 升级 Composer 入口后保留命令和配置，运行时加载 phptars | 核对 dstPath 和 namespacePrefix。Composer 模式不接受 --coder。旧版 c_struct 与 UniPacket 需要迁移到 TARS_Struct 和 TUPAPI |

## 旧版参数与默认值

以下选项适用于更新后的源码构建。已发布的旧版二进制仍按其原有规则处理。内置生成器会拒绝未知选项、无效取值和不匹配的输出模式。

- Node.js 和 TypeScript 可用 `--compat=tars2node --ts --r --base=idl --dir=gen Service.tars`。相对输入、输出和包含目录以 idl 为基准。--relative 在指定文件不存在时回退到基准目录中的同名文件。--r 为依赖生成独立模型文件。纯模型无需安装 @tars/rpc。
- `--long-type=number` 为默认值。需要保留 64 位整数时选择 `--long-type=string` 或 `--long-type=bigint`。原生入口用 `--ts_out=runtime=tars,long_type=bigint:gen`，Web 模型用 `--ts_out=web,long_type=string:gen`。bigint 需 ES2020。请从数据源保留精确值，JSON 中用十进制字符串传递大整数。
- 普通兼容模式默认沿用 20200627 版的布尔初值 true。使用 `--bool-default=false` 匹配 20240216 版。Web 模型默认 false。显式 IDL 默认值优先。无默认值的枚举字段使用首项。--enum-reverse-mappings 为 JS 增加数值到名称的映射。--string-binary-encoding 将普通字符串按 Buffer 处理，map 的字符串键仍为文本。
- C++ 的 --currentPriority 优先使用当前目录的同名文件。启用跟踪的 SDK 可记录同步、异步和延迟响应。--without-trace 关闭生成的跟踪逻辑，--unjson 不记录参数内容。
- Python 的 `--base-package=com.example` 生成 `com/example/模块名/文件名.py` 并使用限定导入，仍依赖 tars.kernel。省略时兼容入口保留平铺布局。
- Android 使用 --agent 为旧版 TUP SDK 生成 Agent 和回调，不与 --client 混用。Objective-C 的 --header 指定依赖模型的头文件前缀。

### 旧项目的可选参数

- `tars2node --r-minimal Root.tars` 递归生成依赖，仅保留所需类型。显式输入的模型全部保留。`--r-reserved=Lib::Extra,Lib::Limit` 自动开启精简，并额外保留指定成员及其依赖。
- `tars2node --optimize=s` 在入口模型中保留流编解码，省去 `create`、`new`、`toObject`、`readFromObject`、`toBinBuffer` 和结构体键辅助方法。依赖这些 API 或结构体 map 键时用默认的 `--optimize=0`。
- `tars2cpp --sql` 生成 `toSql` 和 `fromSql`，需要 TarsCpp 的 MySQL 支持和 MySQL 头文件。容器和嵌套结构体以 JSON 存储。`--xml` 生成结构体的 XML 方法。用 `'--xml=[echo,get*]'` 为匹配的方法开启 XML 请求分发。`--tarsMaster` 使用旧 SDK 的主调标志，新 SDK 通过请求上下文传递 `TARS_MASTER_KEY`。
- `tars2android --with-charset=GBK` 与旧工具一样，不改变 Java 源码。需要 GBK 报文时请配置运行时输入和输出流。

### 默认值与旧调用方

- Java 和 Android 默认省略等于 IDL 默认值的可选标量、枚举及字符串。若旧系统逐字节比较报文，使用 `tars2java --check-default=false Sample.tars` 或 `tars2android --check-default=false Sample.tars`。原生写法为 `--java_out=check-default=false:gen` 或 `--android_out=check-default=false:gen`。以 Sample 的 Msg 为例，id 为 42 且 text 为空串时，默认写出 `002a`，关闭检查后写出 `002a1600`。null 引用仍省略。
- 迁移 Java 插件配置时，`tars2java` 也接受 `--checkDefault=false` 和 `--packagePrefixName=com.example.`。后者等效于 `--package-prefix=com.example`。`--servant=true` 生成服务端接口，`--servant=false` 生成客户端，省略时两者都生成。原生入口可用 `package_prefix` 和 `mode=servant|client|all`。这些参数用于 CLI，Maven 插件的 TUP 和字符集配置仍需在项目中核对。
- Go 和 Java 复用对象读取缺少可选字段的报文时，该字段恢复 IDL 默认值。例如，读入 `002a` 会清空 Msg.text。依赖增量合并的项目应自行记录字段是否出现并显式合并。写入默认值的选项不改变解码行为。
- C 的同名枚举成员使用 `模块_枚举_成员`，如 `Alpha_State_Ready`。默认保留第一个头文件定义的短名。跨模块调用应使用完整名称，或使用 `--c_out=enum_prefix=true:gen` 仅生成完整名称。
- Objective-C 旧工程使用 `tars2oc` 对接 TarsObjectV2。Foundation 模型使用 `--objc_out=models_only:gen`。Swift 的 Codable 模型使用 `--swift_out=models_only:gen`。Kotlin 使用 `--kotlin_out=gen`，按新增后端独立测试。

### TUP 与旧版 SDK

TUP 是统一的协议名称。历史 SDK 中的 WUP 名称仍用于部分文件、包和类型。旧脚本可以继续使用原参数。

需要原工具布局时，可以用 `tarsc --compat=tars2python --legacy-sdk --dir=gen Sample.tars`。同一个 `--legacy-sdk` 在 tars2android、tars2cs、tars2python（含 tars2py）、tars2php 下分别等价于 `--agent`、`--runtime=wup`、`--runtime=legacy`、`--tup`。省略时保留现有默认行为。Agent 需要原版 SDK，不能与 `--client` 合用。请将新旧布局输出到不同目录，避免遗留同名类型。

- `tars2cs --runtime=tup Sample.tars` 是 C# 兼容入口的默认行为，使用 `Tup.Tars`，按 IDL 生成 `Sample_const.cs`。原生写法为 `--csharp_out=compat=tars2cs,runtime=tup:gen`。仍引用 `Wup.Tars` 的项目请保留原来的 `--runtime=wup`，该选项还会将同模块常量和枚举合并到 `<模块名>_const.cs`。请在一次调用中传入所有相关 IDL。
- PHP 的 `--tup`、`--runtime=tup` 和原生 `--php_out=compat=tup:gen` 使用同一个生成器。旧参数 `--wup`、`--runtime=wup` 和原生 `compat=wup` 仍有效，文件名与内容保持一致。
- `tars2php --tup Sample.tars` 生成依赖旧版 `tars.php` 的 `Sample_wup.php`。旧参数 `--coder`、`--header`、`--with-tars` 和 `--check-default` 均选择此模式，不能与 `--composer` 混用。与旧 C++ 工具一致，只生成 `c_struct` 编解码，`--coder` 不生成 RPC，字段均写入。不带这些参数时继续生成 phptars 代码。

### 旧调用代码与运行库

- C++ 同步服务端按 JSONVERSION 读写请求和响应，返回值键为 `tars_ret`。`--unjson` 关闭 JSON 支持。服务端可继续覆盖复杂输入参数的右值引用重载，默认转发到原有实现。
- Node.js 的 JSON 请求会恢复模型、字段默认值和请求中提供的 out 参数。TS 客户端和声明文件提供 `SharedFunctionInfo`、代理静态方法描述和枚举元数据。RPC 项目需安装 `@tars/rpc` 与 `@tars/stream`。
- Android 模型提供公开的 `clone()`、`equals()` 和 `hashCode()`。声明 key 后按键比较。
- `tars2python --runtime=legacy Sample.tars` 生成 `com/qq/Demo/Sample.py`（模块为 Demo），代理继承旧 SDK 的 `tars.__rpc.ServantProxy`。原生参数为 `--python_out=runtime=legacy:gen`。默认仍使用 tars.kernel。
- `tars2php --runtime=protocol Sample.tars` 使用旧版 `Tars\Protocol` 的模型和编解码接口。原生参数为 `--php_out=compat=protocol:gen`。代理继承 `Tars\Client\CommunicatorConfig`，调用前需通过 `$proxy->tarsSetInvoker($callable)` 接入项目的传输实现，回调接收方法名和含 out 引用的参数数组。未设置时代理抛出 `LogicException`。Composer 和默认 CLI 仍使用 phptars。
- `tarsc --rust_out=enum_default=first:gen Sample.tars` 让未声明默认值的枚举使用首个成员。默认策略为零值。显式传入的零和未知值均保留。

## 回退演练

1. 若摘要、离线解析、API、编码或 RPC 检查失败，暂停对应语言的推广。保存失败命令、IDL、工具摘要和日志。
2. 执行 `unset TARSC_EXECUTABLE TARSC_BIN`，清除构建参数和 CI 覆盖。用新构建目录和原 SDK 重配 CMake。若 wheel 内置了候选工具，重新安装原 wheel。还原旧启动器和 PATH。Java、Rust 和 PHP 需恢复历史发行版才能使用旧生成器。
3. 回退共享安装时按[安装说明](distribution.zh.md)用当前锁卸载，再用上一份已验证锁和包安装。保留历史包和文档链接。
4. 在空目录重新生成，编译原业务调用方，复测失败用例和[双向调用](../test/compat/README.zh.md)。记录结果后再恢复稳定配置。避免覆盖手写文件或混用两版输出。

已移除独立版 `tools/tars2python`。依赖 `tars.__rpc` 的项目应保留旧 SDK，迁移到 wheel 前请核对导入路径和生成目录。参见 [C++ 兼容工具](other-tools.zh.md)。
