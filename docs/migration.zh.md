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
| php tars2php.php tars.proto.php | 升级 Composer 入口后保留命令和配置，运行时加载 phptars | 核对 dstPath 和 namespacePrefix。新版不支持 --coder。旧版 c_struct 与 UniPacket 需要迁移到 TARS_Struct 和 TUPAPI |

## 回退演练

1. 若摘要、离线解析、API、编码或 RPC 检查失败，暂停对应语言的推广。保存失败命令、IDL、工具摘要和日志。
2. 执行 `unset TARSC_EXECUTABLE TARSC_BIN`，清除构建参数和 CI 覆盖。用新构建目录和原 SDK 重配 CMake。若 wheel 内置了候选工具，重新安装原 wheel。还原旧启动器和 PATH。Java、Rust 和 PHP 需恢复历史发行版才能使用旧生成器。
3. 回退共享安装时按[安装说明](distribution.zh.md)用当前锁卸载，再用上一份已验证锁和包安装。保留历史包和文档链接。
4. 在空目录重新生成，编译原业务调用方，复测失败用例和[双向调用](../test/compat/README.zh.md)。记录结果后再恢复稳定配置。避免覆盖手写文件或混用两版输出。

已移除独立版 `tools/tars2python`。依赖 `tars.__rpc` 或 `--base-package` 的项目应保留旧 SDK，迁移到 wheel 前请核对导入路径和生成目录。参见 [C++ 兼容工具](other-tools.zh.md)。
