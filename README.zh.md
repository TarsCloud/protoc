# Tars IDL 编译器 tarsc

[Homebrew、APT、WinGet 安装和自动发布](docs/release.zh.md)

[English](README.md) · [候选包安装与版本锁定](docs/distribution.zh.md) · [兼容性测试](test/compat/README.zh.md) · [迁移与回退（预览）](docs/migration.zh.md) · [编解码一致性测试](test/conformance/README.md) · [10×9 RPC 互操作测试](test/interop/extended/README.md) · [开发者手册回归测试](test/handbook/README.md)

[C++ 兼容工具的构建和使用](docs/other-tools.zh.md)

[C、C#、Objective-C 和 Android 编解码](docs/other-tools.zh.md) · `tarsc --android_out=gen test/compat/p6/Sample.tars` 只生成数据类型与编解码。用 `tarsc --android_out=client:gen test/compat/p6/Sample.tars` 可额外生成轻量 RPC 客户端。

**命令行语言**（v1.1.2 起）

`tarsc`、`tars2*` 和 `tarsmerge` 依次读取 `--lang=en|zh`、`TARSC_LANG`、`LC_ALL`、`LC_MESSAGES`、`LANG`。均未设置时，Windows 使用用户界面语言，macOS 使用首选语言。中文区域（如 `zh_CN.UTF-8`、`zh_TW`）显示简体中文，其他区域和 `C`、`POSIX` 显示英文。文件编码和生成内容不变。脚本如需匹配英文提示，可设置 `TARSC_LANG=en`。

```sh
tarsc --lang=zh --help
tars2cpp --version --lang=en
```

校验并解压宿主机 ZIP 后执行 `./tarsc install --prefix "$HOME/.local"`。安装、版本解析及 SDK 组装均内置于同一个程序，无需 Python。详见[安装和卸载](docs/distribution.zh.md)。

从同一份 .tars 定义生成多种语言的结构、枚举和接口。源码构建需要 Go 1.25+。在此仓库根目录运行以下命令。

```bash
go build -o tarsc ./cmd/tarsc
./tarsc --list-langs
./tarsc -o cpp:gen/cpp -o java:gen/java -o rust:gen/rust --manifest_out=gen/files.json hello.tars
```

可使用 -I 设置 IDL 搜索路径，--dependency_out 记录依赖，--help 查看选项。输出路径请使用真实目录和普通文件，生成代码、归档及辅助文件时会拒绝符号链接。写入 Make 依赖时会转义空格、`$` 和 `#`。遇到无法安全表示的文件名，请重命名文件或省略依赖输出选项。可选的 `pb2tarscpp` 插件接受可移植的 `.proto` 和 `.protodevel` 相对路径。

支持生成代码的语言与已通过运行时验证的语言范围见候选包指南。现有项目默认工具保持不变。

[Push Callback 使用与测试](test/interop/PUSH.md)覆盖 10 种客户端和 9 种服务端。可用 `./build.sh test-interop --push` 验证基础四种语言。

已有 TarsGo 项目可用 `--compat=tars2go` 保留目录布局，Python 可用 `--compat=tars2py --dir=Test` 直接写入包目录。参见 [Go 和 Python RPC 复测](test/compat/README.zh.md)。

Node 项目使用 `--compat=tars2node --client`，增加 `--ts` 输出 TypeScript。需要结构体直接 long 字段保留 64 位精度时，参见[十进制字符串模式](test/conformance/README.md#nodejstypescript-和-kotlin)。PHP 项目保留 Composer 配置入口。参见 [P5 复测](test/compat/README.zh.md)。

[C#、Swift、Objective-C 和独立工具（预览）](docs/other-tools.zh.md)
