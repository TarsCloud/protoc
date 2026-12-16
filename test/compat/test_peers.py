"""Use generated Go bindings as the peer for other candidate runtimes."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

from test_go_python import port, root, run, server

fixtures = Path(__file__).parent / "peers"


def build_go(work, compiler):
    repo = root / "go"
    shutil.copytree(repo / "examples/EchoTestServer", work,
                    ignore=shutil.ignore_patterns("tars-protocol", "EchoTestServer"))
    shutil.copy(fixtures / "EchoTest.tars", work)
    run(work, "go", "mod", "edit", "-replace=github.com/TarsCloud/TarsGo=" + str(repo))
    run(work, compiler, "--compat=tars2go", "-module", "EchoTestServer",
        "-outdir", "tars-protocol", "EchoTest.tars")
    imp = work / "EchoTestImp.go"
    imp.write_text(imp.read_text().replace("[]int8", "string"))
    shutil.copy(fixtures / "client.go.in", work / "client/client.go")
    for binary, source in [("echo-server", "."), ("echo-client", "./client")]:
        run(work, "go", "build", "-mod=mod", "-o", binary, source)


def check(work, compiler, prefix):
    build_go(work, compiler)
    endpoint = port()
    addr = f"StressTest.EchoTestServer.EchoTestObj@tcp -h 127.0.0.1 -p {endpoint} -t 3000"
    conf = (work / "EchoTestServer.conf").read_text().replace("12015", str(endpoint))
    conf = conf.replace("</application>", "<client>\nsync-invoke-timeout=3000\n</client>\n</application>")
    (work / "local.conf").write_text(conf.replace("12014", str(port())).replace("logpath=/tmp", "logpath=."))
    for name in ["echo.py", "echo.js"]:
        shutil.copy(fixtures / name, work)
    run(work, compiler, "--compat=tars2py", "--dir=StressTest", "EchoTest.tars")
    sample = root / "python/example/HelloServer/Test.HelloServer.config.conf"
    lines = [line for line in sample.read_text().splitlines()
             if not line.strip().startswith(("node=", "locator=", "stat=", "property="))]
    (work / "python.conf").write_text("\n".join(lines).replace("Test.", "StressTest.")
        .replace("app=Test", "app=StressTest").replace("Hello", "EchoTest")
        .replace("0.0.0.0", "127.0.0.1").replace("11111", str(endpoint)).replace("16009", str(port())))
    peers = {"Python": ([sys.executable, "-u", "echo.py"], ["--config=python.conf"])}
    for lang in ["js", "ts"]:
        for mode in ["--client", "--server"]:
            flags = ["--ts"] if lang == "ts" else []
            run(work, compiler, "--compat=tars2node", "--dir=" + lang, *flags, mode, "EchoTest.tars")
        peers[lang] = (["node", "echo.js", "./" + lang], [])
    run(work, prefix / "node_modules/.bin/tsc", "--strict", "--skipLibCheck", "--target", "es2020",
        "--module", "commonjs", "ts/EchoTestProxy.ts", "ts/EchoTest.ts")
    with server(work, endpoint, "./echo-server", "-config=local.conf"):
        for lang, (cmd, _) in peers.items():
            run(work, *cmd, addr)
            print(lang, "-> Go passed")
    for lang, (cmd, flags) in peers.items():
        with server(work, endpoint, *cmd, *flags):
            result = run(work, "./echo-client", str(endpoint), stdout=subprocess.PIPE)
            assert result.stdout.strip() == "0 跨语言", result.stdout
            print("Go ->", lang, "passed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--build-go", type=Path, help="Build only the Go peer in a new directory for PHP")
    args = parser.parse_args()
    os.environ["GOWORK"] = "off"
    compiler = os.environ["TARSC_EXECUTABLE"]
    if args.build_go:
        build_go(args.build_go, compiler)
    else:
        prefix = Path(os.environ["NODE_TEST_ROOT"]).resolve()
        with tempfile.TemporaryDirectory(dir=prefix) as tmp:
            check(Path(tmp) / "peer", compiler, prefix)
