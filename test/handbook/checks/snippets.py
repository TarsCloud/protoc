import os
import re
import shlex
import shutil
from pathlib import Path

from checks import report
from checks.commands import blocks, generate_page, snippet
from checks.core import (
    DEMO,
    GUIDE,
    ROOT,
    TIMEOUT,
    compiler_path,
    execute,
    free_ports,
    go_env,
    require,
    service,
)


def snippets(cwd):
    for src in ("Hello.tars", "UserService.tars"):
        shutil.copy(GUIDE / src, cwd)
    quick = cwd / "quick"
    quick.mkdir()
    shutil.copy(GUIDE / "Hello.tars", quick)
    generate_page("quickstart.md", quick)
    (quick / "check.py").write_text(snippet("quickstart.md", "quick-python"))
    runner = re.search(r"运行 `(python3 [^`]+)`", (GUIDE / "quickstart.md").read_text())
    require(runner, "Missing Python invocation")
    execute([os.getenv("TARSPYTHON_BIN", "python3"), *shlex.split(runner.group(1))[1:]], quick,
            dict(os.environ, PYTHONPATH="", PYTHONOPTIMIZE="1"), "1 Tars")
    shutil.copy(GUIDE / "Fields.tars", cwd)
    for page in ("nodejs.md", "typescript.md", "types.md"):
        generate_page(page, cwd)
    binary = compiler_path()
    execute([binary, "--go_out=gen/go", "--python_out=gen/python", "--rust_out=src/generated",
             "Hello.tars", "UserService.tars"], cwd)
    python = os.getenv("TARSPYTHON_BIN", "python3")
    env = dict(os.environ, PYTHONPATH=str(cwd / "gen/python"), PYTHONOPTIMIZE="1")
    execute([python, "-c", """
from Sample.Fields import Fields
from Demo.UserService import UserInfo
f, u = Fields(), UserInfo()
if f.enabled is not False or type(f.data) is not bytes or type(f.big) is not int:
    raise TypeError(vars(f))
u.tags.append("dev")
u.attrs["role"] = "dev"
if u.tags[0] != u.attrs["role"]:
    raise ValueError("container mismatch")
"""], cwd, env)
    generate_page("options.md", cwd)
    execute([python, "-c", "from pkg.Hello import User; print(User().no)"], cwd,
            dict(env, PYTHONPATH=str(cwd / "gen")), "0")
    (cwd / "fields.py").write_text(snippet("types.md", "extremes"))
    execute([python, "fields.py"], cwd, env)
    result = (cwd / "command.log").read_text().strip()
    require(result == blocks("types.md", "text")[0].strip(), f"Unexpected Fields round trip: {result}")
    for page, name in (("python.md", "codec"),
                       ("types.md", "containers"), ("python.md", "servant")):
        code = snippet(page, name)
        if name == "servant":
            code += '\nprint(HelloImp().hello(1, "Tars", None))\n'
        execute_result = {"codec": "1 Tars", "servant": "Hello, Tars"}.get(name)
        (cwd / "check.py").write_text(code)
        execute([python, "check.py"], cwd, env, execute_result)
    go = go_env(cwd)
    (cwd / "check.go").write_text(snippet("go.md", "go-codec"))
    execute(["go", "run", "-mod=mod", "check.go"], cwd, go, "1 Tars")
    imports = ('package main\nimport "example.com/hello/gen/go/testapp"\n'
               'import "github.com/TarsCloud/TarsGo/tars"\n')
    (cwd / "server.go").write_text(imports + snippet("go.md", "go-server") + '\nfunc main() { serve() }\n')
    (cwd / "client.go").write_text(imports + 'import "fmt"\nfunc main() {\n' +
                                   snippet("go.md", "go-client") + '}\n')
    for side in ("server", "client"):
        execute(["go", "build", "-mod=mod", "-o", side, side + ".go"], cwd, go)
    shutil.copy(DEMO / "hello.conf", cwd)
    (cwd / "src/lib.rs").write_text(snippet("rust.md", "rust-lib"))
    (cwd / "sdk").symlink_to(Path(os.getenv("TARSRUST_DIR", ROOT / "rust")).resolve())
    (cwd / "Cargo.toml").write_text((DEMO / "Cargo.toml.in").read_text().replace("@RUST@", "sdk"))
    execute(["cargo", "check", "--lib", "--quiet"], cwd)
    (cwd / "node_modules").symlink_to(Path(os.environ["NODE_TEST_ROOT"]) / "node_modules")
    report.step("debug example")
    debug_example(cwd, python)
    report.step("client snippets")
    (cwd / "declarations.ts").write_text("""
import {TestApp} from "./gen/js/HelloProxy";
const proxy: TestApp.HelloProxy = new TestApp.HelloProxy();
const response: Promise<string> = proxy.hello(1, "Tars").then(r => r.response.return);
""")
    execute(["node", "node_modules/typescript/bin/tsc", "--strict", "--target", "ES2020",
             "--module", "commonjs", "--types", "node", "--noEmit", "declarations.ts"], cwd)
    (cwd / "big.cjs").write_text(blocks("types.md", "js")[0])
    execute(["node", "big.cjs"], cwd, expected="9007199254740993")
    require("-9223372036854775808" in (cwd / "command.log").read_text().splitlines(), "Lost int64 precision")
    for name in ("node-model", "node-service", "node-client"):
        path = name + ".cjs"
        (cwd / path).write_text(snippet("nodejs.md", name))
        if name == "node-service":
            execute(["node", "-e", "require('./node-service.cjs').prototype.hello("
                     "{sendResponse: console.log}, 1, 'Tars')"], cwd, expected="Hello, Tars")
        elif name == "node-model":
            execute(["node", path], cwd)
    for name in ("ts-client", "ts-service"):
        (cwd / (name + ".ts")).write_text(snippet("typescript.md", name))
    execute(["node", "node_modules/typescript/bin/tsc", "--strict", "--skipLibCheck",
             "--target", "ES2020", "--module", "commonjs", "--types", "node",
             "--noEmit", "ts-client.ts", "ts-service.ts"], cwd)
    (cwd / "rpc.py").write_text(snippet("python.md", "sync") + snippet("python.md", "callback"))
    free_ports([10000])
    execute(["node", "node-client.cjs"], cwd, error=r"error|Error", timeout=min(20, TIMEOUT))
    with service("go-hello", cwd, ["./server", "--config=hello.conf"]):
        execute(["./client"], cwd, expected="Hello, Tars")
        execute(["node", "node-client.cjs"], cwd, expected="Hello, Tars", timeout=min(20, TIMEOUT))
        execute([python, "rpc.py"], cwd, env, "Hello, Tars")
        require((cwd / "command.log").read_text().splitlines().count("Hello, Tars") == 2,
                "Missing Python callback response")


def debug_example(cwd, python):
    debug = cwd / "debug"
    debug.mkdir()
    shutil.copy(GUIDE / "Hello.tars", debug)
    guide = (GUIDE / "debug.md").read_text()
    link, = re.findall(r'`(ln -s [^`]+)`', guide)
    execute(["bash", "-ec", link], debug)
    generate_page("debug.md", debug)
    output = []
    for lang, file in (("python", "write.py"), ("js", "read.cjs")):
        code, = blocks("debug.md", lang)
        (debug / file).write_text(code)
        command, = re.findall(r"执行 `([^`]*" + re.escape(file) + r")`", guide)
        cmd = shlex.split(command)
        env = dict(os.environ, PYTHONPATH="")
        if lang == "python":
            key, env["PYTHONPATH"] = cmd.pop(0).split("=", 1)
            require(key == "PYTHONPATH" and cmd[0] == "python3", "Incorrect debug Python command")
            cmd[0] = python
        execute(["bash", "-c", '"$@" > output.txt', "debug", *cmd], debug, env)
        output.extend((debug / "output.txt").read_text().splitlines())
    expected, = blocks("debug.md", "text")
    require(output == expected.splitlines() == ["0001160454617273", "1 Tars", "0001160454617273"],
            f"Incorrect cross-language debug example: {output}")
