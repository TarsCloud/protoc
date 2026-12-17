"""Execute the multi-file guide with each target's own SDK."""
import os
import secrets
import shlex
import shutil
from pathlib import Path

from checks.commands import blocks, snippet
from checks.module_probes import compile_cs, native_pair
from checks.core import DEMO, GUIDE, ROOT, SUITE, bash, compiler_path, execute, go_env, require, service, shell_env


PAGE = "multi-file.md"


def modules(lang, cwd):
    shutil.copytree(GUIDE / "idl/modules", cwd / "idl/modules")
    env = shell_env(cwd)

    def command(marker):
        block, = [b for b in blocks(PAGE, "sh") if marker in b and "cp demo/modules/client.rs" not in b]
        return block

    if lang in ("c", "objc"):
        execute(bash(command("--c_out=enum_prefix")), cwd, env)
        native_pair(lang, cwd)
        if lang == "c":
            return
    if lang == "rust":
        execute(bash(command("--rust_out=src/generated")), cwd, env)
        (cwd / "sdk").symlink_to(Path(os.getenv("TARSRUST_DIR", ROOT / "rust")).resolve())
        (cwd / "Cargo.toml").write_text((DEMO / "Cargo.toml.in").read_text().replace("@RUST@", "sdk"))
        (cwd / "src/main.rs").write_text(snippet(PAGE, "batch"))
        execute(["cargo", "run", "--quiet"], cwd, expected="42 20")
        changed = snippet(PAGE, "batch").replace("id: 42", "id: 73").replace("State::CLOSED", "State::OPEN")
        (cwd / "src/main.rs").write_text(changed)
        execute(["cargo", "run", "--quiet"], cwd, expected="73 10")
        execute(bash(command("--rust_out=src/graph")), cwd, env)
        (cwd / "src/main.rs").write_text(snippet(PAGE, "graph"))
        execute(["cargo", "run", "--quiet"], cwd, expected="42 1")
        go_env(cwd)
        rpc(cwd, env, lang)
        return
    if lang == "python":
        execute(bash(command("--python_out=gen/pair")), cwd, env)
        python_pair(cwd)
        descriptor_pair(cwd, env)
        delivery(cwd, env)
        return
    execute(bash(command("merge --out=All.tars")), cwd, env)
    root = cwd / "gen/merged"
    if lang == "go":
        go_env(cwd)
        for action in ("build", "test"):
            execute(["go", action, "-mod=mod", "./gen/merged/go/..."], cwd, env)
        go_packages(cwd, env)
        rpc(cwd, env, lang)
    elif lang == "csharp":
        (cwd / "Main.cs").write_text("""
using App;
class Handler : ServiceServant {
    public override State next(State state, out Job job) {
        if (state != State.OPEN) throw new System.Exception();
        job = new Job { Id = 42, State = State.CLOSED };
        return job.State;
    }
    static int Main() {
        var proxy = new ServicePrx();
        proxy.SetInvokeFunc(new Handler().Dispatch);
        State result = proxy.next(State.OPEN, out Job job);
        return (int)result == 20 && job.Id == 42 && (int)job.State == 20 ? 0 : 1;
    }
}
""")
        compile_cs(cwd, "gen/merged/cs/App/*.cs")
    elif lang == "objc":
        execute(["clang", "-fobjc-arc", "-fsyntax-only", root / "objc/AppAll.m"], cwd)
    elif lang == "php":
        execute([os.getenv("TARSPHP_BIN") or "php", "-r", r"""
require 'gen/merged/php/App/All.php';
$params = (new ReflectionMethod(\App\ServiceProxy::class, 'next'))->getParameters();
if (count($params) !== 2 || !$params[1]->isPassedByReference() ||
    (string)$params[1]->getType() !== \App\Job::class) exit(2);
$job = new \App\Job();
$job->id = 42;
$batch = new \App\Batch();
$batch->jobs->pushBack($job);
if ($job->state !== \App\State::CLOSED || $job->state !== 20) exit(1);
"""], cwd)
    elif lang == "swift":
        execute(["swiftc", "-typecheck", root / "swift/App/AppTypes.swift"], cwd)
        (cwd / "main.swift").write_text(snippet(PAGE, "models"))
        block = command("--swift_out=models_only,namespaced")
        execute(bash(block), cwd, env, "Lin 7 42")
        (cwd / "main.swift").write_text(snippet(PAGE, "models").replace("Lin", "Mei").replace("id = 7", "id = 9"))
        execute(bash(block), cwd, env, "Mei 9 42")
        inputs = shlex.split(block.splitlines()[0])[2:]
        for src in reversed(inputs):
            execute([compiler_path(), "--swift_out=models_only,namespaced:gen/separate", src], cwd)

        def files(directory):
            return {p.relative_to(directory): p.read_bytes() for p in directory.rglob("*.swift")}

        require(files(cwd / "gen/separate") == files(cwd / "gen/models"), "Swift incremental output mismatch")
        for group, pair in (("app", inputs[:2]), ("orders", inputs[2:])):
            for src in pair:
                execute([compiler_path(), "--swift_out=models_only:" + group, src], cwd)
            execute(["swiftc", "-typecheck", *cwd.glob(group + "/*/*.swift")], cwd)
    else:
        raise ValueError(lang)


def rpc(cwd, env, lang):
    shutil.copytree(DEMO / "modules", cwd / "demo/modules")
    setup, = [b for b in blocks(PAGE, "sh") if "--go_out=gen/rpc" in b]
    build, start = setup.strip().rsplit("\n", 1)
    execute(bash(build), cwd, env)
    marker = "cp demo/modules/client.rs" if lang == "rust" else "go run -mod=mod demo/modules/client.go"
    client, = [b for b in blocks(PAGE, "sh") if marker in b]
    with service("shop", cwd, shlex.split(start)):
        execute(bash(client), cwd, env, "20 42 20")
    # Check the unmodified client with no server and then a fresh server-only value.
    execute(bash(client), cwd, env, error="(?i)error|panic|refused|timeout", timeout=45)
    server = cwd / "demo/modules/server.go"
    original = server.read_text()
    for result, field in ((10, 20), (20, 10), (10, 10)):
        nonce = 1000 + secrets.randbelow(1000000)
        text = original.replace("Id: 42, State: app.State_CLOSED", f"Id: {nonce}, State: app.State({field})")
        server.write_text(text.replace("return job.State, nil", 'println("received next", int32(state), job.Id)\n'
                                       f'\treturn app.State({result}), nil'))
        execute(bash(build), cwd, env)
        with service("shop", cwd, shlex.split(start)):
            expected = f"{result} {nonce} {field}"
            execute(bash(client), cwd, env, expected)
            require(f"received next 10 {nonce}" in (cwd / "server.log").read_text(), "missing Service.next request")
            if (result, field) == (10, 20):
                wrong_states(cwd, lang, client, env, nonce, expected)


def wrong_states(cwd, lang, client, env, nonce, expected):
    # The call and ID remain real. Neither constant nor swapped states may pass.
    go = lang == "go"
    path = cwd / ("demo/modules/client.go" if go else "demo/modules/client.rs")
    original = path.read_text()
    expr = "int32(state), job.Id, int32(job.State)" if go else "state.0, job.id, job.state.0"
    require(expr in original, "Update the state mutation fixture")
    left, middle, right = expr.split(", ")
    try:
        for change, wrong in ((f"{right}, {middle}, {left}", 10), (f"20, {middle}, 20", 20)):
            text = original.replace(expr, change)
            if go and wrong == 20:
                text = text.replace("state, err :=", "_, err :=")
            path.write_text(text)
            execute(bash(client), cwd, env, f"20 {nonce} {wrong}")
            require(expected not in (cwd / "command.log").read_text().splitlines(), "Accepted invalid RPC states")
    finally:
        path.write_text(original)


def python_pair(cwd):
    inputs = ["idl/modules/Common.tars", "idl/modules/Orders.tars"]
    execute([compiler_path(), "--python_out=layout=flat:gen/flat", "--go_out=gen",
             "--go_opt=module=example.com/hello/gen", *inputs], cwd)
    python = os.getenv("TARSPYTHON_BIN") or "python3"
    env = dict(os.environ, PYTHONPATH="gen/pair:gen", PYTHONOPTIMIZE="0")
    (cwd / "check_pair.py").write_text(snippet(PAGE, "pair"))
    execute([python, "check_pair.py"], cwd, env, "Lin 7 20 21")
    (cwd / "check_pair.py").write_text(snippet(PAGE, "pair").replace("Lin", "Mei").replace("id = 7", "id = 9"))
    execute([python, "check_pair.py"], cwd, env, "Mei 9 20 21")
    execute([python, "-c", """
from Common.Common import User
from Orders.Orders import Pair, _Directory_methods
from pathlib import Path
p = Pair()
assert _Directory_methods["lookup"][1][0][1] is User
p.local.name = "Lin"
p.external.id = 7
u = User()
u.id = 8
p.reviewers.append(u)
Path("python.bin").write_bytes(p.toBuffer())
"""], cwd, env)
    shutil.copy(SUITE / "fixtures/pair.go.in", cwd / "main.go")
    execute(["go", "run", "-mod=mod", "main.go"], cwd, go_env(cwd))
    # After merging both modules live in one source. Native packages keep
    # distinct exports, while a single flat module must reject duplicates.
    execute([compiler_path(), "merge", "--out=Both.tars", inputs[-1]], cwd)
    execute([compiler_path(), "--python_out=gen/pair", "Both.tars"], cwd)
    execute([compiler_path(), "--python_out=layout=flat:bad", "Both.tars"], cwd, error="both export State")
    execute([python, "-c", """
from pathlib import Path
from Common import Both as merged_common
from Orders import Both as merged_orders
from Common import Common
from Orders import Orders
from flat import Common as FC, Orders as FO
for common, orders in [(Common, Orders), (FC, FO), (merged_common, merged_orders)]:
    p = orders.Pair()
    assert (p.current, p.other) == (20, 21)
    p.fromBuffer(Path("go.bin").read_bytes())
    assert type(p.local) is orders.User and type(p.external) is common.User
    assert type(p.reviewers[0]) is common.User
    assert (p.local.name, p.external.id, p.other, p.reviewers[0].id) == ("Lin", 42, 11, 8)
"""], cwd, env)


def go_packages(cwd, env):
    owners = "Model Context Codec Bytes Json Fmt Tars BaseF RequestF Tup Current Endpoint Tools".split()
    (cwd / "Buyer.tars").write_text("".join(
        f"module {name} {{ struct Buyer {{ 0 require int id; }}; enum State {{ READY = 1 }}; }};\n"
        for name in owners))
    fields = "".join(f"{i} optional {name}::Buyer buyer{i};" for i, name in enumerate(owners))
    (cwd / "Query.tars").write_text(
        '#include "Buyer.tars"\nmodule Search { struct Filter {' + fields +
        '20 optional Model::State state = Model::READY; 21 optional map<string, vector<Codec::Buyer>> rows;'
        '}; interface Query { int find(Model::Buyer buyer); }; };')
    execute([compiler_path(), "--go_out=imports", "--go_opt=module=example.com/hello/imports",
             "Buyer.tars", "Query.tars"], cwd, env)
    execute(["go", "build", "-mod=mod", "./imports/..."], cwd, env)
    inputs = ["idl/modules/cycle/" + name for name in ("Model.tars", "Account.tars", "Service.tars")]
    args = [compiler_path(), "--go_out=packages", "--go_opt=module=example.com/hello/packages"]
    execute([*args, *inputs], cwd, error="Go package import cycle: accounts -> app -> accounts")
    partial, = [b for b in blocks("go.md", "sh") if "--descriptor_set_out=cycle.json" in b]
    execute(bash(partial), cwd, env)
    require([p.name for p in (cwd / "gen/model").rglob("*.go")] == ["Model.go"], "Expected only Model.go")
    execute([compiler_path(), "--descriptor_set_in=cycle.json", "--go_out=bad", "Service.tars"],
            cwd, error="Go package import cycle")
    block, = [b for b in blocks("go.md", "sh") if "-module-cycle" in b]
    execute(bash(block), cwd, env)
    for package in ("Model/App", "Account/Accounts", "Service/App"):
        require(any((cwd / "legacy" / package).glob("*.go")), "Missing package " + package)
    for name in inputs[:2]:
        path = cwd / name
        path.write_text(path.read_text().replace("module App", "module Common").replace("App::", "Common::"))
    execute([*args, *inputs], cwd)
    for action in ("build", "test"):
        execute(["go", action, "-mod=mod", "./packages/..."], cwd, env)


def descriptor_pair(cwd, env):
    block, = [b for b in blocks(PAGE, "sh") if "--descriptor_set_out=entry.json" in b]
    execute(bash(block), cwd, env)
    sample, = [b for b in blocks(PAGE, "sh") if "PYTHONPATH=gen/replay" in b]
    for root in ("gen/source", "gen/replay"):
        path, interpreter, *args = shlex.split(sample.replace("gen/replay", root))
        require(path == "PYTHONPATH=" + root and interpreter == "python3", "Invalid replay command")
        execute([os.getenv("TARSPYTHON_BIN") or interpreter, *args], cwd, dict(env, PYTHONPATH=root), "73 tea")
        execute([os.getenv("TARSPYTHON_BIN") or "python3", "-c", """
from Entry.Entry import Line
from Account.Types import User
from Sales.Types import Item
line = Line()
line.buyer.id = 73
line.item.name = 'tea'
copy = Line()
copy.fromBuffer(line.toBuffer())
assert type(copy.buyer) is User and type(copy.item) is Item
print(copy.buyer.id, copy.item.name)
"""], cwd, dict(os.environ, PYTHONPATH=root, PYTHONOPTIMIZE="0"), "73 tea")


def delivery(cwd, env):
    commands, = [b for b in blocks("advanced.md", "sh") if "--descriptor_set_out=service.json" in b]
    execute(bash(commands), cwd, env)
    sample, = [b for b in blocks("advanced.md", "sh") if "PYTHONPATH=gen/sdk" in b]
    path, interpreter, *args = shlex.split(sample)
    require(path == "PYTHONPATH=gen/sdk" and interpreter == "python3", "Invalid SDK invocation")
    execute([os.getenv("TARSPYTHON_BIN") or interpreter, *args], cwd, dict(env, PYTHONPATH="gen/sdk"), "73 20")
