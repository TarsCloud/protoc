# 编译器变更日志

[English](CHANGELOG.md) · [兼容性说明](docs/release-notes.zh.md)

## 1.0.0

- [安装说明](docs/release.zh.md)涵盖七个平台的独立包、Homebrew、APT 和 WinGet。
- tarsc 内置 install、uninstall、resolve、bundle，兼容原有锁文件及安装记录。ZIP、SDK 和摘要改由 Go 生成。
- 增加宿主机包、摘要锁、离线缓存、共享安装和输出清单。
- 增加项目显式接入和旧命令适配。[迁移与回退](docs/migration.zh.md)列出参数和输出路径。
- 增加新旧生成代码混合调用及 Python、Node、PHP 与 Go 的双向测试。
- 保留现有默认值和旧工具。切换前核对 C++ 头文件差异、Go 同名模块合并和 Python 输出目录。
