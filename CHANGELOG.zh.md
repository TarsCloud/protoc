# 编译器变更日志

[English](CHANGELOG.md) · [兼容性说明](docs/release-notes.zh.md)

## 1.1.0 (2026-12-17)

- 2026-12-18 重新发布。统一各语言工具、`tars2case` 和 `tarsmerge` 的 `--version` 输出，增加联系邮箱。新版安装脚本默认从 CNB Maven 下载。
- 同版本重发后 ZIP 和二进制摘要已变。请将 SDK 的 `tarsc.lock`、签名和离线 ZIP 同步更新，保留原锁的项目需保留原安装包。
- 内置 C++ 协议头沿用旧版 TarsCpp 的防重复包含宏，避免混用时重复定义。
- 修复 Windows 输入与输出位于不同盘符时的生成失败，保留同名 IDL 覆盖保护。Rust 枚举未指定默认值时使用零值。
- 将 `tars2case` 迁入 Go 编译器。可以继续使用原命令，也可以运行 `tarsc case` 或 `tarsc --compat=tars2case`，支持 JSON 和 Web 输出。
- 改进多文件编译、嵌套参数文件、依赖清单和描述符集合的处理。生成前检查重名、路径冲突和已有文件的来源，减少增量构建误覆盖。
- 修复多语言生成器对跨文件引用、默认值及标识符的处理。C++ 代理将 `routekey` 写入请求状态，`pb2tarscpp` 通过 Protobuf 生成上下文写入文件。
- 新增[开发者手册回归测试](test/handbook/README.md)，扩展 C# 编解码及 Python 响应包测试。
- 增加 Homebrew 和 APT 真实安装验证，识别 WinGet 贡献者协议未签署状态。

## 1.0.0

- [安装说明](docs/release.zh.md)涵盖七个平台的独立包、Homebrew、APT 和 WinGet。
- tarsc 内置 install、uninstall、resolve、bundle，兼容原有锁文件及安装记录。ZIP、SDK 和摘要改由 Go 生成。
- 增加宿主机包、摘要锁、离线缓存、共享安装和输出清单。
- 增加项目显式接入和旧命令适配。[迁移与回退](docs/migration.zh.md)列出参数和输出路径。
- 增加新旧生成代码混合调用及 Python、Node、PHP 与 Go 的双向测试。
- 保留现有默认值和旧工具。切换前核对 C++ 头文件差异、Go 同名模块合并和 Python 输出目录。
