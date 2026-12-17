# tarsc 版本变更

[中文详细记录](CHANGELOG.zh.md) · [English changelog](CHANGELOG.md)

## v1.1.0 (2026-12-17)

- 内置 C++ 协议头沿用旧版 TarsCpp 的防重复包含宏，避免混用时重复定义。
- 支持 Windows 跨盘生成代码，保留同名 IDL 覆盖保护。
- 将 `tars2case` 集成到 tarsc，保留旧命令入口。使用 `tarsc case --json Demo.tars` 可生成 JSON 用例。
- 改进多文件编译、依赖追踪和多语言生成。升级时若生成器报告输出冲突，请先核对文件来源和输出路径。
- 修复 C++ 代理的 `routekey` 传递和 `pb2tarscpp` 输出。使用这些功能的项目需要重新生成代码。
- 新增手册示例回归测试，扩充 C#、Python 和安装渠道验证。

## v1.0.0

- 发布七个平台的编译器安装包，支持 Homebrew、APT 和 WinGet。
- 提供版本锁定、离线缓存、共享安装和旧命令适配。
