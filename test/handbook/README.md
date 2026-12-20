# tarsc 开发者手册回归测试

在 protoc 仓库根目录运行。测试直接读取 Tars 中文 docs 仓库里的 `dev/tarsc` 手册、IDL 和示例。测试程序、断言和运行说明由 protoc 维护。无需把脚本复制到 docs。

## 快速开始

当前源码下，docs 还通过 [catalog.py](checks/catalog.py) 检查中文首页、导航、环境、安装、Kubernetes、基础协议、语言指南、Hello World 和示例索引中的本地链接，检查 Rust 入口及编译器解析提示。它从基础概念页和 Node 指南提取命令，实际生成 C++、Go、JavaScript 和 TypeScript 文件，并验证 C++ 数组、字节容器与指针的行为。历史备份和外站不在这组检查内。

完整 Tars 工作区的 all 包含以下两个目标。也可在 protoc 根目录用 `bash test/handbook/verify.sh sdk-guides platforms` 单独运行。这两组会实际执行。sdk-guides 检查各 SDK 独立选出的锁定程序，platforms 使用选定的编译器。若旧编译器缺少必需能力，按失败处理。

- [sdk-guides](test_sdk_guides.py) 校验版本表的七个锁、当前宿主机程序 SHA-256、实际版本及提交。检查 CMake 的锁解析、Go 启动器生成包和 Make 工程编译、Rust interop、JS/TS 脚手架、PHP Composer 两种配置和 Python wheel。先安装锁定程序，准备 Go 依赖、Cargo 离线缓存、Node、PHP CLI 和含 TarsPython 的虚拟环境。可设置 TARSC_CACHE_DIR、TARSPYTHON_BIN 和 TARS_COMPOSER_PHP（默认 php，需支持普通脚本和 -l）。需要逐项定位时执行 `python3 -B test/handbook/test_sdk_guides.py -v`。另一个 build 目标在 TarsJava 副本运行 Gradle 的 :interop:checkKotlinRpc、:tars-android:test 和 :tars-android:offlineZip。
- [platforms](checks/platforms.py) 读取平台页中的 CMake、SwiftPM、.NET 8、ARC 和 Android 代码。额外要求 Clang 与 AddressSanitizer、CMake、.NET 8 SDK、包含 TarsKit 的 tup/tup-swift、JDK 21 和两个 Android JAR。C、C# 和 Swift 比对相同的结构体字节。[wire.py](wire.py) 用 Go 编码 13 个 int32 边界值，让 C 的两种 char 配置、Swift 和 C# 解码后逐字节回写。平台组还验证同名 Swift 类型的正反例、Objective-C 两种内存管理方式、.NET 多项目和 Kotlin 调用 Java 代理。Windows 示例的宿主机编译、Android 辅助类的 JVM 调用与以下原生任务分别报告。

### 独立环境检查

以下四项依赖网络或指定平台，独立于 all。对同一个 protoc 检出的 POSIX 任务，rpc_slot 会串行执行占用共享端口的检查。不同检出和手工启动的示例仍需错开。

1. `python3 -B test/handbook/clean_checkout.py` 在空目录按入门页检出源码，编译固定提交并运行 Go 两端。CI 用 TARS_CLEAN_DOCS_SHA 选择与其他任务相同的手册版本，本地默认使用公开 master。
2. 在 Windows Developer PowerShell 设置 TARSCPP_DIR，准备 PATH 中的 tarsc.exe、cl.exe、pwsh，运行 `python -B test/handbook/windows.py`。该任务编译 probe.obj，并在临时盘符上重复生成后检查来源标记，结束后释放盘符。带锁路径使用临时 SDK 副本、实际 PowerShell 解析器和本次构建的程序摘要，检查 PATH 中错误版本、带空格的缓存路径和显式覆盖摘要错误。
3. `python3 -B test/handbook/android_app.py` 使用 TarsJava 的 Gradle Wrapper、SDK 34、JDK 21、unzip 和 Android Gradle Plugin 8.7.3。先启动空闲的 API 34 模拟器，设置 ANDROID_SERIAL 为其 emulator- 开头的序列号，设置 TARSC_DEMO 为当前编译器绝对路径。脚本从 SDK 源码副本分别构建离线 ZIP 和隔离 Maven 仓库，执行 app.md 中的设置、应用配置和 Activity，逐个安装 APK，用 UI Automator 核对成功与断连页面，最后卸载。已存在 demo.handbook 会报错。SDK 运行器可用仓库变量 TARS_HANDBOOK_EMULATOR 开启这一步，未配置会记录跳过。

4. `python3 -B test/handbook/public_sdks.py` 按版本页检出公开 TarsTup 和 TarsJava，确认缺失的模块并构建 CMake 工程。macOS 额外运行不依赖新版 SDK 的 Swift 和 Objective-C 模型。该任务不能代替配套版本的二进制和 APK 验证。

在 Tars 总仓库中，默认使用与 protoc 同级的 docs 和语言 SDK。请确保 docs 检出包含 `dev/tarsc/demo/run.sh`。单独检出时，可通过以下环境变量指定绝对路径。

| 变量 | 作用 |
| --- | --- |
| `TARS_ROOT` | 包含 go、java、rust 等 SDK 的 Tars 总仓库，默认为 protoc 的父目录 |
| `TARS_DOCS_DIR` | 中文 docs 仓库根目录，应包含 SUMMARY.md 和 dev/tarsc，默认为 `$TARS_ROOT/docs` |
| `TARSC_DEMO` | 指定待测编译器，优先于 TARSC_EXECUTABLE。两者均未指定时用 Go 在临时目录构建当前检出的 cmd/tarsc |

默认构建自动选用 `current`。指定外部编译器时，除独立的 build 外，所有目标都在执行前根据版本和完整构建提交识别 `1.0.0`、`1.1.0-dev.2` 和 `1.1.0`（按 current 检查），打印二进制 SHA-256 供复核。没有构建信息的本地二进制、旧的 `1.1.0-dev` 或其他版本需要显式指定 `TARS_HANDBOOK_BASELINE`。可选值为以上版本及 `current`。按实际源码能力选择，旧提交也可能显示 2.0.0-dev。未识别出基准时会在运行前退出，单跑某个语言也遵守此规则。摘要日志不能代替安装器的完整性校验。

仅检查文档需要 Bash、Python 3.9+、POSIX 进程组和 GNU Make。从源码构建需要 Go。语言示例还需要相应 SDK，详见 docs 检出中的 `dev/tarsc/getting-started.md` 和 `dev/tarsc/demo/README.md`。build 使用 Java 工程锁定的编译器。

可单独运行 `python3 -B test/handbook/test_runner.py`，检查默认值示例的三层编译器选择顺序、未知编译器的拒绝逻辑、跳过原因和失败步骤。此检查由 CI 单独运行，不计入手册的 25 组。

不传参数默认运行 docs，支持一次指定多组。只想检查某种语言时用目标名，例如 `bash test/handbook/verify.sh python`。

```sh
./build.sh test-handbook docs boundaries
bash test/handbook/verify.sh go compatibility
bash test/handbook/verify.sh snippets multi-file negative
bash test/handbook/verify.sh orders projects
bash test/handbook/verify.sh build
./build.sh test-handbook all
```

## 选择检查范围

| 目标 | 实际执行 | 额外依赖 |
| --- | --- | --- |
| docs | 四团队九文件发布、嵌套清单与 Make 依赖、无源码消费、Python 重复生成与归档、相对文件链接、代码围栏、IDL、单行命令、14 份产物清单、生成选项的实际效果、离线 ZIP、安装与卸载、版本切换、Make 增量构建和回退 | GNU Make，临时目录支持硬链接 |
| boundaries | 对照 14 种语言的 Fields 声明或编码类型，核对枚举 int32 边界、浮点溢出及下溢、数组、指针、字段编号、JVM 参数槽位、重复键、多路由参数、循环引用、JAR、ZIP 和服务模板保留 | 与 docs 一致，无需语言 SDK |
| orders | 执行手册的 Bash 片段，启动 Go 服务，验证重复写入不覆盖、金额和编号校验、分页边界、缺失订单和四种客户端的成功与失败响应 | Go、TarsGo、TarsCpp、JDK、Java 运行库和 npm |
| projects | CMake 首次构建、无变更、修改 IDL、恢复丢失的头文件，Cargo 启动服务并运行客户端，TypeScript 编译与实际调用，执行 npm 脚本 | Go、TarsGo、CMake 3.18+、显式设置 TARSCPP_INSTALL、Rust 与 TarsRust 和 npm |
| snippets | 从正文提取 Python 编解码、容器、服务方法与异步回调、Go 编解码与两端 RPC、Node.js 模型、服务方法和调用、TypeScript 类型检查、Rust 库片段 | Go、Python、Node.js、TypeScript、Rust 及对应 SDK |
| multi-file | 多文件工程（`dev/tarsc/multi-file.md`）的 Go 构建和测试、Java 编译、C++ 头文件语法检查和 Python 跨包导入、代理方法和嵌套对象的二进制往返，严格比对标准输出。docs 核对 manifest 的文件集合与依赖列表，csharp 目标编译多模块代理并调用 Query.find | Go、JDK、C++、Python 及对应 SDK |
| compatibility | 两版 UserInfo（`dev/tarsc/evolution.md`）的双向互读、旧端转发、必填字段、改号、改类型、复用编号、默认值、未知枚举值及旧代理调用参数换序后的新分发器 | Go 和 TarsGo |
| negative | 非法 IDL、丢失引用、非法参数、缺 SDK、端口冲突、RPC 超时、故意改坏的示例及进程清理 | docs 的依赖、Go、Python、Node.js 及对应 SDK |
| build | 临时复制 Java 工程，执行 Gradle 构建和本地发布，再检查 SDK 摘要与独立 Maven 工程 | Java 子模块、已缓存的锁定编译器、JDK 21、Maven 和依赖下载渠道 |

[团队分包与升级](checks/teams.py) 直接运行 multi-team.md 中的发布和消费命令。docs 检查隔离发布、按模型或接口拆包及依赖缺失。multi-file 在独立进程验证旧版、新版和回滚版的订单读写，检查新增字段的空值与非空值，并验证改类型、移动 tag 和新增必填字段会使历史数据解码失败。go 目标还会构建与标准库、TarsGo 同名的业务包。C 和 C++ 分别以两种顺序编译同名头文件。单独检查文件与父目录冲突可运行 `go test ./pkg/compiler ./cmd/tarsc`。

当前源码版的四团队工程从 `dev/tarsc/commerce.md` 提取命令。docs 检查发布和交付文件。multi-file 运行 Go build/test、C++ 三个服务头文件联合编译和独立 Python ZIP 编解码。其余 11 个目标分别检查这份工程的编译、类型检查或模型加载，报告中对应 commerce SDK。RPC 联调由各语言示例和 orders 负责。单独运行 CLI 防覆盖、来源标记和命名检查可用 `go test ./cmd/tarsc`。

语言目标包括 c、csharp、swift、objc、go、cpp、java、kotlin、android、node、typescript、python、php、rust。各目标实际调用方式见能力对照表（`dev/tarsc/capabilities.md`）。

- 10 种客户端分别调用 Go 服务，要求输出 `Hello, Tars 42`。Go 还按独立工程步骤（`dev/tarsc/getting-started.md`）构建两个入口。Rust 客户端使用带空格、& 和 | 的 SDK 路径。
- C++、Java、Kotlin、Node.js、TypeScript、Python、PHP 和 Rust 服务分别接受 Go 的 Hello 和 UserService 调用，验证批量查询、容器、更新返回码和 `Hello, Tars 42`。PHP 另测单次 Hello 调用。
- cpp、java、kotlin、android 还会提取各自正文中的代码片段并补齐编译所需的入口或类。php 使用本地 SDK 的自动加载器运行正文客户端并加载服务实现，不检查 Composer 安装。
- C、C#、Swift、Objective-C 执行本地程序，要求输出 `1 Tars`。另行编译 C# 同步 out 示例和 Swift 可选枚举的 JSON 示例。后者依次检查缺失、null、显式 0 和未知值 77 的错误路径。Android 在 JVM 上验证。

当前源码的多模块检查见 [modules.py](checks/modules.py)。仅运行 multi-file 时只需要上表中的四种语言环境。需要覆盖同模块拆分、跨模块同名和合并产物时，在具备相应 SDK 的机器上执行以下目标。

```sh
bash test/handbook/verify.sh docs multi-file go python rust csharp php swift objc c negative
bash test/handbook/verify.sh cpp node typescript java kotlin android
```

- Python 与 Go 双向交换 Pair，检查原生和 flat 布局的嵌套类、枚举默认值、容器元素与 RPC 返回类型。negative 会改坏导入、替换输出为常量，确保 docs 能拦截。
- Rust 运行同模块拆分、第三方间接引用和四文件菱形依赖。Rust 和 Go 目标分别启动独立 Go 服务，调用 next 并检查 `20 42 20`。两个目标都需要 TarsGo 和本机 10000、10002 端口。C# 调用进程内 Dispatch，PHP 检查模型、向量和代理引用参数。docs 读取描述文件，核对方法名、输入、返回值与 out 类型。
- [多语言专项检查](checks/module_probes.py)验证 Policy 的两个枚举常量分别为 20 和 21。Java、Kotlin、Android 在 [JVM 用例](checks/literals.py)中检查同名类型。C 在默认模式与 enum_prefix 模式下编译并二进制往返。Objective-C 独立编译并运行分文件和合并模型。
- Swift 对比整批与逆序分批生成的结果，并执行 JSON 往返。Python、Swift、Rust 均额外更换输入，避免写死示例结果。negative 在临时副本中删除接口、改动签名、把代码替换为固定输出，要求 docs 报错。
- 无外部 SDK 时运行 `go test ./test/handbook ./cmd/tarsc`。其中 [增量生成测试](../../cmd/tarsc/multifile_test.go)覆盖 11 个后端的同名异源输入、原文件保留与同来源更新。历史版本跳过依赖当前源码的多模块示例。

当前源码的每个语言目标还会运行[默认值验证](checks/literals.py)。使用手册的 Defaults.tars，检查常量链、十六进制 long、非零默认值、转义文本和空字符串。Go、JS、TS 和 Python 同时检查显式零值。Swift 验证 Codable，Objective-C 和 PHP 检查已加载的模型属性，其他目标执行二进制往返。C# 需要 Go 和 TarsGo，用 [Containers.tars](fixtures/Containers.tars) 与 Go 双向读写枚举、嵌套列表、字典、二进制和结构体。此外还会执行进程内 getUsers 和 updateUser。

- 14 种语言都使用 [Boundaries.tars](fixtures/Boundaries.tars) 验证 `010` 与非零起始的枚举，覆盖数字、枚举名和模块限定名。Swift 按 models_only 约定检查可选属性为 nil。Kotlin 另用 [Minimum.tars](fixtures/Minimum.tars) 编译 long 最小值常量、引用和直接默认值并往返读写。
- Go 和 Java 用 [Numeric.tars](fixtures/Numeric.tars) 检查 int32 枚举上下限、float 和 double 的最大有限值及最小正非零值，实际执行二进制往返。
- Go、Rust、Python、Node.js、TypeScript 都解码三组固定报文。`00 07` 只有 id，显式默认值为 20，未指定默认值的枚举为 0。追加 `1c` 表示显式 0，追加 `10 4d` 表示未知数字 77。C# 和 JVM 也验证字段缺失。Swift 和 C++ 编译并运行 [Aliases.tars](fixtures/Aliases.tars)，检查重值与成员引用别名。
- C# 目标从手册提取枚举调用示例并编译 [跨模块工程](fixtures/shared/Job.tars)，检查同名枚举、同步 out、异步返回值、跨模块结构体与容器。另用手册中的三文件工程验证跨两层模块的结构体读写。`go test ./test/handbook` 在没有这些 SDK 的工作机上也能检查关键[生成结果](generators_test.go)。
- PHP 目标需要 Go 和 TarsGo。[Quotes.tars](fixtures/Quotes.tars) 检查单双侧引号、仅一个引号和转义反斜杠。PHP 写出省略默认值、显式空串两种报文，Go 读取并更新必填字段，PHP 再读回。
- Node.js 直接使用 defaults.md 中的环境准备、生成命令、脚本文件名和启动命令，在 PATH 前放置会报错的另一份 tarsc，确认 TARSC_DEMO 优先。标准输出单独逐行按原文匹配。negative 在临时副本改错版本选择、文件名和命令，确保检查能失败。
- 在 protoc 根目录执行 `go test ./pkg/compiler -run 'Test(Default|Numeric)'`，快速验证有符号和无符号整数边界、常量链、进制、浮点极值、枚举范围与未声明的枚举值。

**全量通过时最后一行是 `25/25 passed`**，包含 11 组检查和 14 种语言。缺依赖算失败。目标失败会输出 FAIL 并继续其他目标，最后返回非零退出码。启动脚本本身出错或收到中断信号时可能提前退出。

### 多文件工程的回归范围

从 protoc 根目录运行 `go test -count=1 ./cmd/tarsc ./pkg/compiler ./test/handbook`。其中 [工程生成测试](../../cmd/tarsc/project_test.go) 和 [交付与冲突测试](../../cmd/tarsc/delivery_test.go) 可以独立于各语言 SDK 运行。要验证生成物的实际行为，再按下表选择 verify.sh 的目标，或运行 `bash test/handbook/verify.sh all`。

| 场景 | 目标与判定 |
| --- | --- |
| Java 和 Kotlin 重复声明同一模块 | java、kotlin 分别编译通配符与显式输入重叠的 Store 和合并版，读取两个常量并核对 Page.count。CLI 测试另检查逆序生成、只重建一个来源时拒绝覆盖且保留原文件 |
| 自动生成的 JVM 类名冲突 | CLI 检查 StoreConst、StoreConsts 及 Foo 的代理、回调、服务端和分发器，分别覆盖单文件、整批、正反顺序分批生成 |
| 四团队独立发版 | [teams.py](checks/teams.py) 逐项核对归属、依赖方向和四个隔离发布目录。docs 验证缺包、版本冲突和按需输出。multi-file 在无 IDL 的应用中验证账户模型升级、旧版互读、回滚和缺失 Finance 的错误 |
| 跨语言命名 | [naming_test.go](../../cmd/tarsc/naming_test.go) 检查大小写冲突、归档、目录别名、关键字、Rust 符号和源码位置。c 与 multi-file 交换顺序包含两份头文件，rust 对含缩写和数字的模块运行 cargo check |
| 嵌套长整数 | node 和 typescript 各与 Go 双向读写 Receipt，覆盖 2^53 两侧和 int64 上下界。配置 NODE_TEST_ROOT 时 multi-file 还会用 Python ZIP 与 Node.js 互读。negative 检查两次生成的 long_type 参数、团队清单和非法跨团队依赖 |
| 两个团队共享描述文件 | docs 执行 advanced.md 的两条发布命令，移除临时 IDL 后生成 SDK，分别修改两份 JSON 触发 Make。python 运行 SDK 示例，CLI 检查输入保护、错误目录、源码元数据、真实协议差异 |
| 两个目录都有 Types.tars | python 在独立进程中分别加载源码和描述文件生成的模型，二进制往返后检查两个嵌套对象的实际类型和值。CLI 测试覆盖自动补全目录、重复描述以及歧义导入 |
| 单文件里业务模块在公共模块之前 | cpp、node、typescript 正序和逆序生成 Policy 与 Common，运行并检查两个枚举常量和字段默认值 |
| 多模块客户端调用 | go、rust 先核对示例输出，再停服确认客户端失败。临时服务端返回随机 Job.id，独立改变函数返回值和 Job.state。检查请求记录，并在客户端副本中写死或交换枚举值，验证输出不再匹配 |
| 多个搜索根存在同名文件 | CLI 测试比较 merge 与直接生成后的字段默认值，检查 -I 的优先级和 --fatal_warnings |
| 多目标依赖 | docs 运行手册 Makefile，验证丢失 modules.d、单个头文件及两者一起丢失后的恢复。修改第三层依赖后只请求 Service.h，随后检查无改动时不再生成。multi-file 还对每次构建的统一目录与分离目录实际编译 Invoice |
| Go 包循环 | go 用手册中的 idl/modules/cycle 三文件工程检查整批生成报错和局部生成成功，分别编译兼容模式和抽出公共模块后的原生模式 |
| C 与 C++ 共用输出路径 | CLI 测试按两种顺序生成，核对冲突后头文件内容，以及旧来源标记升级 |

### 如何复现新的边界用例

- `go` 另外编译一次临时服务，验证服务端拒绝、未知方法、超时后继续读取，以及连接中断后的只读重试。`cpp java kotlin rust` 分别对拒绝请求的服务运行示例客户端，检查非零退出和错误信息。`php` 验证未知对象、未知方法、非法帧和断开连接后正常请求仍然成功。
- `node typescript` 检查独立 long 参数和列表中不安全的编号返回 -2，再调用 Exact 服务验证 8 个 int64 值的完整往返。`projects` 在新目录执行 demo 的 npm 准备步骤并实际调用两个客户端。`snippets` 还验证平铺 Python 包的导入和 JS 声明文件的 TypeScript 类型。
- `boundaries` 用源码编译器检查 Java、Android 和 Kotlin 的代理、回调、协程及服务签名，分别覆盖可接受的参数数量和多一个参数的情况。三个语言目标还会用对应编译器编译可接受的大签名。
- `docs` 在临时 HOME 中用本机程序创建测试 ZIP 和锁文件，只模拟当前平台。离线验证 resolve、清单和生成结果。源码基线额外验证托管安装、切换、回退、share、bundle 和卸载。带签名的在线更新流程使用 `go test ./internal/distribution` 的本地模拟发布服务。

## 文档变更怎样被检查

[测试程序](verify-docs.py)逐条执行手册正文和表格中以 tarsc 开头的单行命令，排除两个语法占位示例。单条命令在独立目录执行，需要连续执行的团队示例使用同一临时工作区，描述文件输入用例先生成所需的 schema。使用 1.0.0 时跳过该版本没有的 case 和 tars2case 命令，以及新版 C++ 路由状态检查。统计按出现次数计算，包含重复命令和帮助查询。新增或删除必测命令时同步检查 REQUIRED_COMMANDS 中的页级下限。

[命令和片段索引](checks/commands.py)中的 SECTIONS 按手册章节标题和代码块语言定位示例。调整章节标题时同步更新对应条目。修改示例后请运行对应组，单独运行 docs 不会执行所有语言片段。测试不执行整页 Shell、远程安装、包管理器升级、外链访问和设备部署。Make 回退通过带调用记录的兼容入口验证，真实旧版工具互通仍需项目自行验证。

`negative-core` 是 negative 的轻量子集，只依赖 Go、TarsGo、Node.js 和 NODE_TEST_ROOT 及 docs 的基础工具，跳过 Python SDK 和订单工程的故障注入。它不单独计入 25 组。negative 检查 Go 截止时间和主动取消、Python 异常回调或等待超时、Node.js 超时。还会在临时副本中改错快速入门的目录树和数量、Go 依赖提交、语言标记命令、默认值输出、多文件工程的 Go 测试路径、Python 解释器和 manifest 参数、订单编译文件、重复写入返回码、分页上限、插件结果路径、生成命令、Python 方法和 Make 依赖参数，并让服务返回错误用户名，只有检测到预期失败才通过。它还会向测试子进程发送 SIGTERM 和 SIGHUP，检查是否清理了模拟的长时间任务。

orders 按顺序执行订单页的初始化、编译、启动和调用。projects 从正文读取 CMake、Cargo 和 TypeScript 命令。在临时空目录执行正文 npm 初始化和安装命令，禁用生命周期脚本、审计和捐赠提示，再核对实际安装的版本。首次运行需能访问 npm 或已有完整缓存，缓存齐全时可设置 `npm_config_offline=true`。node、typescript 和 snippets 仍需按示例准备 NODE_TEST_ROOT。orders 优先使用 TARSCPP_INSTALL，源码布局会在临时目录组合 SDK 头文件和库。projects 的 CMake 示例需要显式设置 TARSCPP_INSTALL。

boundaries 对 `1.0.0`、`1.1.0-dev` 和 `1.1.0-dev.2` 保留历史编号行为检查。当前源码必须拒绝字段编号 256 和第 256 个方法参数。node、typescript、php 和 snippets 还会在运行时核对动态字段的初始值和容器类型。JS、TS 分别验证原生与 tars2node 入口的可选 bool 和显式 false。手册校验和编解码互通分别运行，复用以下命令核对 JS 和 TS 的 64 位整数边界。

```sh
./build.sh test-codec --langs=node,typescript --case=BIN-04
```

## Java 构建

build 会清除子进程的 TARSC_EXECUTABLE 和 TARSC_BIN 覆盖，从 Java 工程的 tarsc.lock 解析编译器。Gradle 缓存齐全时可设置 `TARS_GRADLE_OFFLINE=1`。临时 Maven 仓库仍需下载第三方依赖。若已有本地发布的 JAR，只需单独验证 Maven 和锁文件，可执行以下命令。

```sh
bash test/handbook/verify-jvm.sh
```

[专项脚本](verify-jvm.sh)先验证 SDK 拒绝错误的摘要，再运行 clean、代码生成和 compile，检查 6 个 class 文件。可以追加 Maven 参数，例如 `-o`。build 在临时副本里调用同一脚本。运行 Java、Kotlin 和 Android 语言目标时仍需提前准备运行库（`dev/tarsc/demo/README.md`）。

## 在 CI 中运行

[手册工作流](../../.github/workflows/handbook.yml) 在 Linux 和 macOS 上运行 docs、boundaries、go、compatibility、node、typescript、negative-core 和 BIN-04。先发布包含 dev/tarsc 和各平台指南的手册，再用其完整 SHA 设置 TARS_DOCS_REF 并验证编译器变更。旧手册重跑请配套使用当时的 protoc 工作流和标签映射。resolve 会提前检查平台页，缺页时报告实际手册提交和应调整的变量。日志记录三个仓库的实际提交。工作流在 protoc 中维护，按以下规则选择 TarsCloud/TarsDocs 的版本。

- 相关 PR 使用仓库变量 `TARS_DOCS_REF`，未设置时使用 master。手动运行可用 `docs_ref` 覆盖。
- 每天 UTC 04:37 使用 [docs_revision.py](docs_revision.py) 中 `SCHEDULED_RELEASE` 对应的固定提交。更新计划任务的版本需要在本仓库提交变更并审核。需要立即联动时，已授权的发布任务可向 protoc 发送 `repository_dispatch`，事件类型为 `tars-docs-handbook`，`client_payload.docs_sha` 填写可信的 40 位手册提交 SHA。该事件运行 protoc 默认分支的工作流。
- 推送 v 开头的标签前，先在 `docs_revision.py` 的 `SDK_REVISIONS` 中加入经审核的标签和完整手册提交 SHA，再同步仓库变量 `TARS_DOCS_RELEASES`，值为 JSON 对象，键是完整标签名，值是对应的 40 位手册提交 SHA。保留旧标签映射以便重跑。两处映射不一致、缺少映射、事件 SHA 无效或检出缺少手册时直接失败。

### 每日与发布全量任务

使用带 self-hosted、macOS 和自定义标签的独立运行器，仓库变量 `TARS_HANDBOOK_RUNNER` 填自定义标签。仅每日计划和受信任的 v 标签使用该运行器，PR 和外部 dispatch 使用 GitHub 托管环境。应限制发布标签创建权限，使用干净的专用运行器。日常未配置标签会提示跳过完整 SDK 任务，发布标签缺少配置会报错。

在运行器环境设置 `TARS_ROOT` 指向已初始化的 SDK 总仓库，按 demo/README.md 准备工具和库，包括 JDK 21、Kotlin、TarsJava 锁定程序及 JAR、TARSCPP_INSTALL、NODE_TEST_ROOT、TarsPython、带 phptars 的 PHP CLI、Rust、Mono/Roslyn 和 Apple 工具链。先在运行器上用相同环境运行一次 all。工作流单独检出 protoc 和托管任务验证过的 docs 提交，自动设置 TARS_DOCS_DIR。没有发布相应 docs 提交时，先发布或手动选择包含手册的 docs_ref。工作流只验证代码，发布流程需将验证结果设为发布前置条件。

`./build.sh test-handbook` 与 `bash test/handbook/verify.sh` 接受相同的目标。`./build.sh test-all` 在指定 TARS_DOCS_DIR 或总仓库已检出手册时追加 docs 和 boundaries。单独检出 protoc 仍可运行原有测试。需要本地完整 SDK 的发布前检查使用 `./build.sh test-handbook all`。

在普通构建机上先执行 docs。按依赖将其他任务分组，例如在有 Go 和 TarsGo 的机器上运行以下步骤。

```sh
set -e
./build.sh test-handbook docs boundaries
TARS_VERIFY_TIMEOUT=600 bash test/handbook/verify.sh go compatibility
```

全量运行还要求 Apple Foundation、Swift、PHP 扩展等依赖。同一检出的自动任务会等待端口锁。先停掉手动启动的服务，确保本机 10000 至 10002 端口可用。

每条构建和客户端命令、每次服务启动默认各 300 秒，部分故障测试使用更短的超时。脚本结束后清理临时目录和本次启动的进程组。强制终止进程或主机掉电时无法保证清理。失败时查看命令与日志，再按手动步骤（`dev/tarsc/demo/README.md`）复现。测试会执行仓库中的代码和 Makefile，请使用可信检出。

### 跨语言互读与运行结果

当前源码的 node 和 typescript 目标各自生成一份乱序模型，与 Go 双向交换二进制，检查嵌套结构、tag 15、16 和 255、缺失字段、空集合、多键 UTF-8 数据和有符号 64 位边界。kotlin 会在 JVM 加载临界数据类和超限普通类，实际读写 128 个 long。java 另外检查 127 个 long 时保留全参构造、128 个时无参构造和 setter 仍可读写。java 和 android 也加载大参数代理。snippets 直接运行排查页的 Python 和 Node 代码。历史版本保留原有验证范围，不能据其通过推断已具备源码修复。

如需留档，在 protoc 根目录运行以下命令。每次调用使用独立的文件名。

```sh
TARS_HANDBOOK_REPORT="$PWD/handbook.json" ./build.sh test-handbook all
```

报告的 baseline 表示选择的兼容基准。results 按目标记录状态和耗时，cases 按主要步骤记录 passed、failed、interrupted 或带原因的 skipped。目标仅跳过时记为 skipped，部分执行并存在跳过项时为 partial。两者都不计入通过数。counts 汇总四种结果。默认失败返回非零，设置 TARS_REQUIRE_COMPLETE=1 后不完整的结果也会返回非零，SDK 工作流已启用此设置。报告记录编译器版本和 SHA-256，revisions 和 dirty 分别记录检出提交与工作区是否有本地变动。dirty 为 true 时应另存补丁。tools 按目标收集相关工具和依赖版本，包括 Kotlin、C++、Swift、PHP 和 phptars、Mono 和 Roslyn，以及 NODE_TEST_ROOT 下的 TypeScript、@tars/rpc 和 @tars/stream。无法读取的版本为 null。外部预编译库和容器未必来自检出提交。检查失败时查看对应目标的控制台日志，缺少结果的目标尚未完成。build 单独运行时由 SDK 自行选择编译器。

CI 先解析一次文档提交，再固定该 SHA 运行各平台任务。任务摘要列出已执行和未执行项，并上传 JSON。未配置 SDK 运行器时，计划任务会在摘要中说明跳过，发布标签任务会失败。版本切换使用隔离 HOME 和本地缓存，设置 `TARS_HANDBOOK_TARSC_1_0_0` 可指定本机可信的 1.0.0 可执行文件。未指定且 Go 可用时构建另一个带测试版本号的程序。无 Go 的离线环境使用包装程序验证 PATH 和切换行为，不代表实际历史发布包已验证。
