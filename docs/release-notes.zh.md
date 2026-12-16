# tarsc 2.0.0-dev 发布说明草案

[English](release-notes.md) · [迁移与回退](migration.zh.md) · [复测步骤](../test/compat/README.zh.md)

2026-12-15 本地候选，尚未发布。默认切换版本和旧工具支持截止日期待定。安装共享程序不会自动改写项目配置。试用前请保留原工具。

## 兼容性结果

旧、新指生成代码的编译器，运行时保持一致。两个方向分别在独立进程中运行。跨语言列使用候选生成代码，Go 与新增运行时使用字符串 Echo，其他四语言用完整矩阵。样例通过只覆盖列出的接口。

| 运行时 | 旧客户端 → 新服务端 | 新客户端 → 旧服务端 | 跨语言与限制 |
| --- | --- | --- | --- |
| C++ | 通过 | 通过 | 四语言 16/16。22 个头文件均有差异，声明名核对无缺失，ABI 待验 |
| Java 21、Rust | 各通过 | 各通过 | 同一矩阵。Java 58 个文件和 Rust 1 个文件与内置版本逐字节一致 |
| Go | 通过 | 通过 | 同一矩阵。Echo 另测字节向量。合并同名模块可能补出旧工具遗漏的定义 |
| Python 3.13 | 通过 | 通过 | Hello 同步和异步。与 Go 双向通过。JSON 浮点文本可能变化，TUP v3、JSON v5 TCP 已验证 |
| Node.js 24、TypeScript 5.9.3 | 通过 | 通过 | JS、TS 客户端和服务端均覆盖 TARS 和 TUP，分别与 Go 双向通过。旧 TS 开启 esModuleInterop 并关闭 useUnknownInCatchVariables，候选保持严格检查 |
| PHP 8.2 | 通过 | 通过 | Composer 合约、TARS v1 和 TUP v3，与 Go 双向通过。使用 TARSProtocol 和 TCP，未启动 Swoole。arm64 扩展需核对 signed char |

Kotlin 没有独立旧版双向结果。[C#、Swift、Objective-C 和独立工具](other-tools.zh.md)保留各自限制。Web 三份缺失的 IDL 未测。发布前需验证干净检出、下游 SDK 指针、平台 CI 和回退记录，并关联各语言与两站文档 PR。旧实现需经过正式版观察期并单独评审。

## 本次程序 SHA-256

本地构建源版本为 4386fa4-dirty。以下摘要仅用于对照测试日志，安装请使用同批次可信锁文件。

- macOS arm64 `a96828600566fa19d45d49faf8d74854c4553dec848017154fe9d926c207642a`
- Linux arm64 PHP `793c1360d0df628bb9f64d96e2da13b8aec9a7939b6daa3c41b70839ebc8f651`

[离线回退演练](../test/compat/test_rollback.sh)恢复了前一批开发包。程序摘要、hello.h 和 C++ 新旧双向调用均通过检查。正式版观察期尚未开始。
