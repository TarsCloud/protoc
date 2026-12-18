import ast
import re
import shlex

from checks.core import PROTOC, DEMO, GUIDE, LOCAL, RPC, compiler_path, execute, require


def blocks(page, lang):
    return re.findall(r"```" + lang + r"\n(.*?)```", (GUIDE / page).read_text(), re.S)


REQUIRED_COMMANDS = {
    "README.md": 14,
    "commerce.md": 10,
    "multi-team.md": 15,
    "debug.md": 3,
    "defaults.md": 2,
    "command.md": 13,
    "evolution.md": 2,
    "cpp.md": 2,
    "examples.md": 6,
    "faq.md": 1,
    "getting-started.md": 2,
    "go.md": 6,
    "install.md": 7,
    "java.md": 4,
    "kotlin.md": 4,
    "migration.md": 11,
    "multi-file.md": 18,
    "nodejs.md": 3,
    "options.md": 10,
    "others.md": 6,
    "android.md": 1, "c.md": 1, "csharp.md": 1, "swift.md": 1, "objc.md": 1,
    "php.md": 1,
    "python.md": 2,
    "quickstart.md": 3,
    "rust.md": 2,
    "types.md": 4,
    "orders.md": 5,
    "tools.md": 7,
    "advanced.md": 11,
    "routing.md": 3,
    "idl.md": 3,
    "typescript.md": 4,
    "versions.md": 1,
    "tarsc.md": 2,
}


def client_command(lang):
    page = "others" if lang in (*LOCAL, "android") else "nodejs" if lang == "node" else lang
    text = (GUIDE / (page + ".md")).read_text()
    cmd = f"bash demo/run.sh {lang}"
    if page == "others":
        output = "1 Tars" if lang in LOCAL else "Hello, Tars 42"
        found = any(f"| `{cmd}` |" in line and line.endswith(f"输出 {output} |") for line in text.splitlines())
    elif lang == "go":
        found = f"`{cmd}`" in text and "`Hello, Tars 42`" in text
    else:
        found = f"| `bash demo/run.sh server` | `{cmd}` | Hello, Tars 42 |" in text
    require(found, f"Incorrect client command or output in {page}.md for {lang}")
    return ["bash", DEMO / "run.sh", lang]


def demo_install():
    block, = [b for b in blocks("demo/README.md", "sh") if "NODE_TEST_ROOT" in b]
    lines = block.splitlines()
    require(lines[:4] == ['export NODE_TEST_ROOT="$(mktemp -d)"', '(', '  set -e', '  cd "$NODE_TEST_ROOT"']
            and lines[-3:] == [")", "bash demo/run.sh node", "bash demo/run.sh typescript"],
            "Incorrect demo setup")
    npm_commands("\n".join(line.strip() for line in lines[4:-3]) + "\n")
    return "\n".join(lines[1:-2])


EXACT_IDS = [0, -1, 42, 2**53-1, 2**53+1, -(2**53+1), -(2**63), 2**63-1]


def defaults_commands(text):
    setup, = re.findall(r"```sh\n(.*?)```", text, re.S)
    link, generate = setup.splitlines()
    require(link == 'ln -s "$NODE_TEST_ROOT/node_modules" node_modules' and
            generate == '"${TARSC_DEMO:-${TARSC_EXECUTABLE:-tarsc}}" --node_out=runtime=tars,long_type=string:gen Defaults.tars',
            "Incorrect defaults setup or compiler selection")
    match = re.search(r"保存为 `([\w.-]+)`，执行 `([^`]+)`", text)
    require(match and match.groups() == ("read-defaults.cjs", "node read-defaults.cjs"),
            "Incorrect defaults script filename or command")
    return setup, match[1], shlex.split(match[2])


def multi_file_commands():
    lines = [line for block in blocks("multi-file.md", "sh") for line in block.splitlines()]
    require(any("--manifest_out=gen/query/files.json" in line.split() for line in lines),
            "Missing multi-file manifest")
    build = "go build -mod=mod ./gen/go/..."
    require(build in lines and any(build in b.splitlines() for b in blocks("go.md", "sh")),
            "Incorrect multi-file Go build")
    go, = [line for line in lines if line.startswith("go test ")] or [""]
    require(go == "go test -mod=mod ./gen/go/..." and
            any(block.splitlines()[-1] == go for block in blocks("go.md", "sh") if "Query.tars" in block),
            "Incorrect multi-file Go test")
    python, = [shlex.split(line) for line in lines if line.startswith("PYTHONPATH=") and "gen/replay" not in line] or [[]]
    require(python == ["PYTHONPATH=gen/query/python", "python3", "check_query.py"],
            "Incorrect multi-file Python interpreter or path")
    source = ast.parse(snippet("multi-file.md", "query"))
    statements = {ast.dump(node) for node in source.body}
    for line in ("from QueryApp.Query import QueryProxy", "from Shared.User import User",
                 "from Base.Base import Meta", "assert callable(QueryProxy.find)",
                 "copy.fromBuffer(user.toBuffer())", "assert type(copy.meta) is Meta",
                 "print(copy.id, copy.meta.traceId)"):
        require(ast.dump(ast.parse(line).body[0]) in statements, f"Incorrect multi-file Python example: {line}")
    page = (GUIDE / "multi-file.md").read_text()
    require("预期输出 `42 trace-001`" in page, "Incorrect multi-file Python output")
    require("`PYTHONPATH=gen/pair python3 check_pair.py`" in page and "应输出 `Lin 7 20 21`" in page,
            "Incorrect multi-file Python pair command")
    require("运行 `cargo run --quiet`" in page and "输出 `42 20`" in page,
            "Incorrect multi-file Rust command")
    require("输出 `Lin 7 42`" in page, "Incorrect multi-file Swift output")
    pair = ast.parse(snippet("multi-file.md", "pair"))
    body = {ast.dump(node) for node in pair.body}
    for line in ("from Common.Common import User as CommonUser", "from Orders.Orders import Pair, User as LocalUser",
                 "pair = Pair()", "assert type(pair.local) is LocalUser", "assert type(pair.external) is CommonUser",
                 "print(pair.local.name, pair.external.id, pair.current, pair.other)"):
        require(ast.dump(ast.parse(line).body[0]) in body, "Incomplete Python Pair example")
    for name, tokens in {
        "batch": ("mod app;", "mod service;", "Batch::default()", "batch.jobs.push(Job", "batch.jobs[0].state.0"),
        "models": ("Orders_Pair()", "JSONEncoder().encode(pair)", "JSONDecoder().decode(Orders_Pair.self",
                   "App_Batch()", "App_Job(", "copy.reviewers?.first?.id", "batch.jobs[0].id"),
        "graph": ("mod client;", "mod gateway;", "Queue::default()", "queue.snapshot.pending.jobs.push(job)"),
    }.items():
        code = snippet("multi-file.md", name)
        require(all(t in code for t in tokens), f"Incomplete multi-module {name} example")
    require("20 42 20" in page and "42 1" in page, "Missing multi-module results")
    return [shlex.split(build), shlex.split(go)], python


def handbook_commands():
    multi_file_commands()
    defaults = (GUIDE / "defaults.md").read_text()
    defaults_commands(defaults)
    require("`tarsc --python_out=gen/policy idl/modules/Common.tars idl/modules/Policy.tars`" in defaults and
            "`PYTHONPATH=gen/policy python3 -c 'from Policy.Policy import LOCAL, EXTERNAL; print(LOCAL, EXTERNAL)'`" in defaults,
            "Incorrect external enum example")
    lines, = blocks("demo/README.md", "text")
    require(lines.splitlines() == list(map(str, EXACT_IDS)), "Incorrect exact ID output")
    require(blocks("defaults.md", "cpp") == [(GUIDE / "Defaults.tars").read_text()], "Defaults.tars differs")
    require(blocks("defaults.md", "text") == ["9007199254740993 42 20\n0 true true\n"],
            "Incorrect defaults output")
    quick = (GUIDE / "quickstart.md").read_text()
    commands = re.findall(r"`(bash [^`]+)`", quick)
    require(commands == ["bash docs/dev/tarsc/demo/run.sh server", "bash docs/dev/tarsc/demo/run.sh go"],
            f"Invalid quickstart commands: {commands}")
    require("预期看到 `Hello, Tars 42`" in quick, "Unexpected quickstart output")
    demo = (DEMO / "README.md").read_text()
    require("`TARS_EXPECT_LANG=node bash demo/run.sh go`" in demo, "Incorrect language probe")
    pinned, = re.findall(r"git -C TarsGo checkout --detach (\S+)", blocks("getting-started.md", "sh")[1])
    workflow = (PROTOC / ".github/workflows/handbook.yml").read_text()
    require(re.fullmatch(r"[0-9a-f]{40}", pinned) and
            re.search(r"repository: TarsCloud/TarsGo\s+ref: " + pinned + r"\s", workflow),
            "TarsGo revision differs from CI")
    demo_install()
    require("`./hello-client`" in (GUIDE / "getting-started.md").read_text(), "Incorrect standalone Go client")
    require("TARSC_OFFLINE=1 tarsc resolve --lock tarsc.lock --assets assets)" in
            blocks("examples.md", "sh")[-1], "Incorrect offline resolve")
    for lang in ("node", "typescript"):
        require(f"`bash demo/run.sh {lang}-exact`" in demo and "`bash demo/run.sh go-exact`" in demo,
                "Missing exact RPC commands")
    for cmd in commands:
        require(cmd in demo, "Inconsistent quickstart and demo commands")
    for lang in (*LOCAL, *RPC):
        client_command(lang)
        require(f"`bash demo/run.sh {lang}`" in demo, f"Missing demo command for {lang}")
    for lang in RPC:
        if lang in ("go", "android"):
            continue
        command = f"`bash demo/run.sh {lang}-server`"
        page = (GUIDE / (("nodejs" if lang == "node" else lang) + ".md")).read_text()
        require(command in demo and command + " | `bash demo/run.sh go` | Hello, Tars 42 |" in page,
                f"Check server command or result for {lang}")
    require("`python3 check.py`" in quick, "Missing quick Python command")
    require("`go generate .`" in (GUIDE / "go.md").read_text(), "Missing go generate command")
    require(blocks("orders.md", "text") == ["42 小林 1990 app\npage 43\nmissing -2\n"],
            "Incorrect order output")
    require("`42 小林 1990`" in (GUIDE / "orders.md").read_text(), "Missing order query output")
    for page in ("orders.md", "typescript.md"):
        npm_commands(blocks(page, "sh")[-1])
    require(blocks("java.md", "sh").count(
        "mvn clean\ntarsc --java_out=target/generated-sources/tars Hello.tars\nmvn compile\n") == 1,
        "Incorrect Maven sequence")
    require("swiftc gen/swift/Demo/DemoTypes.swift main.swift -o read-user\n./read-user\n"
            in blocks("others.md", "sh"), "Incorrect Swift commands")
    return [shlex.split(cmd) for cmd in commands]


def npm_commands(block):
    packages = {}
    for line in block.splitlines():
        if line.startswith("npm install "):
            for spec in shlex.split(line)[2:]:
                if not spec.startswith("-"):
                    name, version = spec.rsplit("@", 1)
                    packages[name] = version
    expected = {"@tars/rpc": "2.0.17", "@tars/stream": "2.1.2", "typescript": "5.9.3", "@types/node": "20"}
    require(packages == expected, f"Incorrect npm dependencies: {packages}")
    require(block.startswith("npm init -y\n"), "Missing isolated npm project")
    return packages


def generate_page(page, cwd, *, skip_modules=False):
    for block in blocks(page, "sh"):
        if skip_modules and "idl/modules/" in block:
            continue
        for line in block.splitlines():
            if line.startswith("tarsc "):
                execute([compiler_path(), *shlex.split(line)[1:]], cwd)


# Locate examples by their public headings. Keep test metadata out of the guide.
SECTIONS = {
    "query": ("Python 多包导入", "python"),
    "graph": ("第三个模块引用已拆分的类型", "rust"),
    "batch": ("一个模块分成多个文件", "rust"),
    "pair": ("两个模块有同名类型", "python"),
    "models": ("两个模块有同名类型", "swift"),
    "cpp-server": ("实现服务", "cpp"),
    "cpp-client": ("调用服务", "cpp"),
    "compatibility": ("用两版 Go 代码验证二进制互读", "go"),
    "cs-enum": ("C# 枚举参数、返回值与 out", "csharp"),
    "cs-out": ("C#", "csharp"),
    "swift-status": ("Swift", "swift"),
    "go-server": ("注册服务", "go"),
    "go-client": ("客户端调用", "go"),
    "go-codec": ("先在本地验证数据", "go"),
    "java-server": ("实现服务", "java"),
    "java-client": ("调用服务", "java"),
    "kt-server": ("服务端", "kotlin"),
    "kt-client": ("客户端", "kotlin"),
    "node-model": ("先检查类型", "js"),
    "node-service": ("实现 hello", "js"),
    "node-client": ("发起调用", "js"),
    "android-client": ("Android", "java"),
    "php-client": ("调用服务", "php"),
    "php-server": ("实现服务", "php"),
    "codec": ("验证编解码", "python"),
    "servant": ("实现服务", "python"),
    "sync": ("调用服务", "python"),
    "callback": ("异步回调与容器", "python"),
    "quick-python": ("用生成的类型读写数据", "python"),
    "rust-lib": ("在已有项目中生成代码", "rust"),
    "extremes": ("用极值和二进制数据验证本机环境", "python"),
    "containers": ("如何填充容器", "python"),
    "ts-client": ("使用代理", "ts"),
    "ts-service": ("实现服务并检查类型", "ts"),
}


def snippet(page, name):
    heading, lang = SECTIONS[name]
    text = (GUIDE / page).read_text()
    sections = re.split(r"^## ", text, flags=re.M)
    found = []
    for section in sections:
        if section.startswith(heading + "\n"):
            found.extend(re.findall(r"```" + lang + r"\n(.*?)```", section, re.S))
    require(len(found) == 1, f"{page}: expected one {lang} example under {heading}")
    return found[0]
