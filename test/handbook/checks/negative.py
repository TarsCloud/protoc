import os
import shutil
import signal
import socket
import time
from pathlib import Path

from checks import report
from checks.commands import generate_page, snippet
from checks.core import (
    DEMO,
    DOCS,
    GUIDE,
    ROOT,
    SUITE,
    compiler_path,
    execute,
    free_ports,
    go_env,
    process,
    report_failure,
    require,
    service,
)


def cancellation(cwd, demo):
    # Replace the launcher in the disposable fixture, never in the checkout.
    (demo / "run.sh").write_text('echo $$ > "$PROBE"\nexec sleep 30\n')
    probe = cwd / "probe"
    # The missing-SDK check launches demo/run.sh before any SDK build.
    # A Swift invocation first compiles unrelated examples on a cold runner.
    cmd = ["bash", SUITE / "verify.sh", "negative-core"]
    for sig in (signal.SIGTERM, signal.SIGHUP):
        probe.unlink(missing_ok=True)
        with process(cmd, cwd, cwd / "signal.log", dict(os.environ, PROBE=str(probe), TARS_DOCS_DIR=str(demo.parents[2]))) as proc:
            deadline = time.monotonic() + 10
            while time.monotonic() < deadline and proc.poll() is None:
                if probe.exists() and probe.read_text().strip():
                    break
                time.sleep(0.05)
            else:
                report_failure(cmd, cwd / "signal.log", "probe did not start")
            pid = int(probe.read_text())
            try:
                proc.send_signal(sig)
                status = proc.wait(timeout=12)
                if status != 128 + sig:
                    report_failure(cmd, cwd / "signal.log", f"signal={sig}, status={status}")
            finally:
                try:
                    os.killpg(pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                else:
                    raise RuntimeError(f"Leaked child group after signal {sig}")


def negative(cwd, *, portable=False):
    binary = compiler_path()
    shutil.copy(GUIDE / "Hello.tars", cwd)
    for source, error in (
        ("module Bad { struct Item { 0 require int ; }; };", "expected field name"),
        ("module A { struct T { 0 require int n; 0 require int v; }; };", "duplicate field tag"),
        ('#include "Missing.tars"', "Missing.tars"),
    ):
        (cwd / "Bad.tars").write_text(source + "\n")
        execute([binary, "--cpp_out=gen", "Bad.tars"], cwd, error=r"Bad.tars:1:\d+:.*" + error)
    execute([binary, "--nope_out=gen", "Hello.tars"], cwd, error="tarsc-gen-nope")
    execute([binary, "--java-mode=wrong", "--java_out=gen", "Hello.tars"], cwd,
            error='unsupported java mode|invalid java option mode="wrong"')
    execute(["bash", DEMO / "run.sh", "go"], cwd, dict(os.environ, TARSGO_DIR=str(cwd / "absent")),
            error="Missing .*go.mod")
    free_ports([10000, 10001, 10002])
    with socket.socket() as listener:
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        listener.bind(("127.0.0.1", 10000))
        listener.listen()
        try:
            free_ports([10000])
        except RuntimeError as exc:
            require("10000 unavailable" in str(exc), str(exc))
        else:
            raise RuntimeError("Busy port not detected")
        # A listening socket with no reader exercises the RPC timeout, not connection refusal.
        (cwd / "node_modules").symlink_to(Path(os.environ["NODE_TEST_ROOT"]) / "node_modules")
        generate_page("nodejs.md", cwd)
        (cwd / "timeout.cjs").write_text(snippet("nodejs.md", "node-client"))
        execute(["node", "timeout.cjs"], cwd, error="remote server timeout", timeout=15)
        execute([binary, "--go_out=gen/go", "--python_out=gen/python", "Hello.tars"], cwd)
        shutil.copy(SUITE / "fixtures/deadline.go.in", cwd / "deadline.go")
        execute(["go", "run", "-mod=mod", "deadline.go"], cwd, go_env(cwd), "deadline and cancel OK")
        if not portable:
            preamble = snippet("python.md", "sync").split("print(proxy.hello")[0]
            (cwd / "callback.py").write_text(preamble + snippet("python.md", "callback"))
            execute([os.getenv("TARSPYTHON_BIN", "python3"), "callback.py"], cwd,
                    dict(os.environ, PYTHONPATH=str(cwd / "gen/python")),
                    error="TimeoutError: hello|RuntimeError: hello failed", timeout=15)

    # Run deliberate regressions against a local copy. External link targets stay read-only.
    docs = cwd / "docs"
    guide = docs / "dev/tarsc"
    shutil.copytree(GUIDE, guide)
    for parent in (DOCS, GUIDE.parent):
        for entry in parent.iterdir():
            dest = docs / entry.relative_to(DOCS)
            if not dest.exists() and not entry.name.startswith("."):
                dest.symlink_to(entry)
    demo = guide / "demo"
    env = dict(os.environ, TARS_ROOT=str(ROOT), TARS_DOCS_DIR=str(docs), PYTHONOPTIMIZE="1", TARSC_DEMO=binary)
    for file, before, after, target, error in (
        ("idl/commerce/account/inputs.args", "idl/commerce/account/AccountTypes.tars", "", "docs", "Incorrect team ownership"),
        ("idl/commerce/payment/PaymentService.tars", '#include "order/OrderTypes.tars"',
         '#include "order/OrderTypes.tars"\n#include "order/OrderService.tars"', "docs", "Forbidden team dependency"),
        ("multi-team.md", 'order.buyer.nickname = "Lin"', "pass", "multi-file",
         "expected=9007199254740993 42 9900 CNY 'Lin'"),
        ("multi-team.md", "PYTHONPATH=rollback/report", "PYTHONPATH=v3/report", "multi-file",
         "Invalid SDK command"),
        ("commerce.md", "long_type=string,client=true:sdk/ts", "client=true:sdk/ts", "docs", "Missing typescript long_type"),
        ("commerce.md", ",long_type=string:sdk/node", ":sdk/node", "docs", "Missing node long_type"),
        ("multi-file.md", snippet("multi-file.md", "pair"), 'print("Lin 7 20 21")\n',
         "docs", "Incomplete Python Pair"),
        ("multi-file.md", snippet("multi-file.md", "batch"), 'fn main() {println!("42 20");}\n',
         "docs", "Incomplete multi-module batch"),
        ("multi-file.md", snippet("multi-file.md", "models"), 'print("Lin 7 42")\n',
         "docs", "Incomplete multi-module models"),
        ("idl/modules/Service.tars", "interface Service {\n        State next(State state, out Job job);\n    };", "", "docs", "Missing Service.next"),
        ("idl/modules/Service.tars", "out Job job", "Job job", "docs", "Missing Service.next"),
        ("idl/modules/Service.tars", "State next(", "int next(", "docs", "Missing Service.next"),
        ("multi-file.md", "go build -mod=mod ./gen/go/...", "go build ./bad/...", "docs", "Incorrect multi-file Go build"),
        ("multi-file.md", "go test -mod=mod ./gen/go/...", "go test ./bad/...", "docs", "Incorrect multi-file Go test"),
        ("multi-file.md", "from Shared.User import User", "from Broken import User", "docs", "Incorrect multi-file Python"),
        ("multi-file.md", "print(copy.id, copy.meta.traceId)", "print(123)", "docs", "Incorrect multi-file Python"),
        ("multi-file.md", "print(copy.id, copy.meta.traceId)", 'print("42 trace-001")', "docs", "Incorrect multi-file Python"),
        ("multi-file.md", "python3 check_query.py", "missing-python check_query.py", "docs", "Incorrect multi-file Python"),
        ("multi-file.md", "--manifest_out=gen/query/files.json", "", "docs", "Missing multi-file manifest"),
        ("android.md", "client:gen/android", "gen/android", "docs", "Incorrect android guide command"),
        ("swift.md", "models_only:gen", "gen", "docs", "Incorrect swift guide command"),
        ("objc.md", "models_only:gen", "gen", "docs", "Incorrect objc guide command"),
        ("csharp.md", "gen/cs", "elsewhere", "docs", "Incorrect csharp guide command"),
        ("c.md", "gen/c", "elsewhere", "docs", "Incorrect c guide command"),
        ("quickstart.md", "可看到 8 个文件", "可看到 88 个文件", "docs", "Incorrect quickstart file count"),
        ("quickstart.md", "HelloPrxProxy.java", "Missing.java", "docs", "Incorrect quickstart file tree"),
        ("getting-started.md", "TarsGo checkout --detach ", "TarsGo checkout --detach 0", "docs", "TarsGo revision"),
        ("demo/README.md", "TARS_EXPECT_LANG=node", "TARS_EXPECT_LANG=wrong", "docs", "Incorrect language probe"),
        ("defaults.md", "保存为 `read-defaults.cjs`", "保存为 `other.cjs`", "docs", "Incorrect defaults script"),
        ("defaults.md", "node read-defaults.cjs", "node not-found.cjs", "docs", "Incorrect defaults script"),
        ("defaults.md", "${TARSC_DEMO:-${TARSC_EXECUTABLE:-tarsc}}", "tarsc", "docs", "Incorrect defaults setup"),
        ("defaults.md", "0 true true", "0 false true", "docs", "Incorrect defaults output"),
        ("demo/README.md", "9007199254740993", "9007199254740992", "docs", "Incorrect exact ID output"),
        ("versions.md", "$HOME/.tars/bin:$PATH", "/nonexistent:$PATH", "docs", "Managed PATH mismatch"),
        ("demo/client.go", '"two": "二"', '"two": "一"', "go", "Missing Unicode update payload"),
        ("demo/server.go", '"lang": "go"', '"lang": "wrong"', "go", "expected lang go, got wrong"),
        ("java.md", "demo/run.sh java`", "demo/run.sh nojava`", "docs", "Incorrect client command"),
        ("getting-started.md", "./hello-client`", "./no-such-client`", "docs", "Incorrect standalone"),
        ("demo/README.md", "@tars/rpc@2.0.17", "@tars/no-such-package@2.0.17", "docs", "Incorrect npm dependencies"),
        ("examples.md", "resolve --lock", "resolve --bogus", "docs", "Incorrect offline"),
        ("options.md", "mode=client,package=com.demo", "mode=all,package=com.demo", "docs", "Unexpected client"),
        ("options.md", "os=true,unjson=true", "os=false,unjson=false", "docs", "Incorrect C[+][+]"),
        ("demo/server.go", "for _, id := range ids {", "for _, id := range []int64{42, 43} {", "go", "expected id 43"),
        ("quickstart.md", "demo/run.sh server", "demo/run.sh nonexistent", "docs", "Invalid quickstart"),
        ("others.md", "swiftc gen/swift/Demo/DemoTypes.swift", "swiftc missing.swift", "docs", "Incorrect Swift"),
        ("java.md", "mvn compile", "mvn nonexistentphase", "docs", "Incorrect Maven"),
        ("advanced.md", "jar tf gen/hello.jar", "jar tf missing.jar", "docs", "Incorrect jar"),
        ("orders.md", "page 43", "page 44", "docs", "Incorrect order output"),
        ("orders.md", "@tars/rpc@2.0.17 ", "", "docs", "Incorrect npm dependencies"),
        ("types.md", "| Python | bool |", "| Python | string |", "boundaries", "Python runtime mapping"),
        ("demo/orders/server.go", "return code.ALREADY_EXISTS, nil", "return code.OK, nil", "orders", "create 44/8/200"),
        ("demo/orders/server.go", "page.Limit > 100", "page.Limit > 1000", "orders", "page 0/101"),
        ("orders.md", "shop-server server.go", "shop-server nonexistent.go", "orders", "nonexistent.go"),
        ("advanced.md", "cat gen/plugin/inputs.txt", "cat gen/plugin/missing.txt", "docs", "missing.txt"),
        ("quickstart.md", "gen/files.json Hello.tars", "gen/files.json Missing.tarz", "docs", "Missing.tarz"),
        ("quickstart.md", "copy.fromBuffer(", "copy.invalid_method(", "snippets", "invalid_method"),
        ("examples.md", "--dependency_out=build/Item.d", "", "docs", "Missing build/Item.d"),
    ):
        if file.startswith(("idl/commerce/", "commerce.md", "multi-team.md")) and os.getenv("TARS_HANDBOOK_BASELINE") != "current":
            continue
        if file == "versions.md" and os.getenv("TARS_HANDBOOK_BASELINE") != "current":
            report.skip("PATH mutation", "historical compiler")
            continue
        if portable and target in ("orders", "snippets", "multi-file"):
            continue
        report.step(f"mutation {file} ({error})")
        path = guide / file
        original = path.read_text()
        require(before in original, f"Update mutation fixture for {file}")
        path.write_text(original.replace(before, after))
        execute(["bash", SUITE / "verify.sh", target], cwd, env, error=error)
        path.write_text(original)
    report.step("server rejection and cancellation")
    if not portable:
        server = demo / "server.go"
        server.write_text(server.read_text().replace('Name: "Tars"', 'Name: "Wrong"'))
        with service("server", cwd, ["env", f"TARS_ROOT={ROOT}", "bash", demo / "run.sh", "server"]):
            execute(["bash", DEMO / "run.sh", "python"], cwd, env, error="Unexpected Tars data")
    cancellation(cwd, demo)
