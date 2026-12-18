# tarsc 版本变更

[中文详细记录](CHANGELOG.zh.md) · [English changelog](CHANGELOG.md)

## v1.1.2 (2026-12-18)

- 编译器、兼容命令和安装管理命令根据系统语言显示中文或英文。可用 `--lang=en|zh` 或 `TARSC_LANG` 覆盖。生成文件和机器可读输出保持不变。
- 新增 Windows、macOS 和 Linux 原生语言检测与 14 种生成器的双语产物一致性测试。手册校验同时支持中英文版本输出。

## v1.1.1 (2026-12-18)

- 统一各语言工具、`tars2case` 和 `tarsmerge` 的 `--version` 输出，增加联系邮箱。`tars2case --version` 现在会打印完整版本信息。
- 新增 CNB Maven 签名包发布，新版安装脚本默认从该渠道下载。原有 v1.1.0 锁文件仍可使用。
- 扩充跨平台、SDK 和手册示例回归测试。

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
