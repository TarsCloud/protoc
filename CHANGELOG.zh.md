# 编译器变更日志

[English](CHANGELOG.md) · [兼容性说明](docs/release-notes.zh.md)

## 1.1.6 (2026-12-31)

- 重新生成时允许覆盖来源标识或生成器不同的文件。同一次调用中的输出冲突仍会报错。

## 1.1.5 (2026-12-27)

- 补齐旧版工具参数、SDK 目录布局和调用接口，支持 TypeScript Web 模型及 Kotlin 具名调用。
- 统一 TUP 名称并保留 WUP 别名。新增 64 位整数精度、真实运行库编译、跨语言 RPC 和候选包安装测试。

## 1.1.2 (2026-12-18)

- 编译器、兼容命令和安装管理命令根据系统语言显示中文或英文。可用 `--lang=en|zh` 或 `TARSC_LANG` 覆盖。生成文件和机器可读输出保持不变。
- 新增 Windows、macOS 和 Linux 原生语言检测与 14 种生成器的双语产物一致性测试。手册校验同时支持中英文版本输出。

## 1.1.1 (2026-12-18)

- 统一各语言工具、`tars2case` 和 `tarsmerge` 的 `--version` 输出，增加联系邮箱。`tars2case --version` 现在会打印完整版本信息。
- 新增 CNB Maven 签名包发布，新版安装脚本默认从该渠道下载。原有 v1.1.0 锁文件仍可使用。
- 扩充跨平台、SDK 和手册示例回归测试。

## 1.1.0 (2026-12-17)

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
