"""Exercise the TarsGo launcher and installed TarsPython wheel in temporary projects."""
import argparse
import contextlib
import os
from pathlib import Path
import shutil
import socket
import subprocess
import sys
import tempfile
import time

root = Path(__file__).resolve().parents[3]


def run(cwd, *cmd, **kw):
    return subprocess.run(cmd, cwd=cwd, timeout=120, check=True, text=True, **kw)


def port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


@contextlib.contextmanager
def server(cwd, endpoint, *cmd):
    with (cwd / "server.log").open("w") as log:
        proc = subprocess.Popen(cmd, cwd=cwd, stdout=log, stderr=log)
        try:
            for _ in range(150):
                if proc.poll() is not None:
                    raise RuntimeError("server exited before accepting connections")
                try:
                    with socket.create_connection(("127.0.0.1", endpoint), timeout=.1):
                        break
                except OSError:
                    time.sleep(.1)
            else:
                raise RuntimeError("server start timeout")
            yield
        except Exception:
            print((cwd / "server.log").read_text(errors="replace")[-2000:])
            raise
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()


def legacy_tool(key):
    tool = Path(os.environ[key]).resolve(strict=True)
    if tool.read_bytes() == Path(os.environ["TARSC_EXECUTABLE"]).read_bytes():
        raise ValueError(f"{key} points to the candidate")
    return tool


def legacy_env():
    return {k: v for k, v in os.environ.items() if k not in ("TARSC_EXECUTABLE", "TARSC_BIN")}


def go_test(work):
    repo = root / "go"
    bindir = work / "bin"
    bindir.mkdir()
    os.environ["GOBIN"] = str(bindir)
    os.environ["PATH"] = str(bindir) + os.pathsep + os.environ["PATH"]
    os.environ["GOWORK"] = "off"
    run(Path(os.environ.get("TARSC_TEST_GO_MODULE", repo / "tars/tools/tars2go")), "go", "install", ".")
    launcher = bindir / "tars2go"
    for bad in [launcher, work / "missing"]:
        proc = subprocess.run([launcher, "--version"], cwd=work, timeout=5,
                              env=dict(os.environ, TARSC_EXECUTABLE=str(bad)), capture_output=True)
        assert proc.returncode != 0
    # This example only consumes the local TarsGo runtime, not protobuf.
    demo = work / "examples/Tars2Go"
    shutil.copytree(repo / "examples/Tars2Go", demo, ignore=shutil.ignore_patterns("tars-protocol"))
    run(demo, "go", "mod", "edit", "-replace=github.com/TarsCloud/TarsGo=" + str(repo),
        "-droprequire=github.com/golang/protobuf", "-droprequire=google.golang.org/protobuf")
    for cycle in (False, True):
        flags = ["-module-cycle", "-without-trace", "-add-servant=false"] if cycle else []
        run(demo, "tars2go", "-module=demo", "-outdir=" + ("cycle" if cycle else "tars-protocol"),
            "-include=base", *flags, "demo.tars")
        run(demo, "go", "test", "-mod=mod", "./...")
    example = work / "examples/EchoTestServer"
    shutil.copytree(repo / "examples/EchoTestServer", example,
                    ignore=shutil.ignore_patterns("tars-protocol", "EchoTestServer"))
    shutil.copytree(repo / "hack/scripts", work / "hack/scripts")
    run(example, "go", "mod", "edit", "-replace=github.com/TarsCloud/TarsGo=" + str(repo))
    endpoint = port()
    conf = example / "EchoTestServer.conf"
    conf.write_text(conf.read_text().replace("12014", str(port())).replace("12015", str(endpoint))
                    .replace("logpath=/tmp", "logpath=."))
    client = example / "client/client.go"
    client.write_text(client.read_text().replace("12015", str(endpoint)))
    run(example, "make", "TARSBUILD")
    generated = example / "tars-protocol/StressTest/EchoTest.tars.go"
    expected = generated.read_bytes()
    generated.unlink()
    (example / "generate.go").write_text(
        "package main\n//go:generate tars2go -module EchoTestServer -outdir tars-protocol EchoTest.tars\n")
    run(example, "go", "generate", "-mod=mod", "generate.go")
    assert generated.read_bytes() == expected
    run(example, "go", "build", "-mod=mod", "-o", "server", ".")
    run(example, "go", "build", "-mod=mod", "-o", "echo", "./client")
    with server(example, endpoint, "./server", "-config=EchoTestServer.conf"):
        result = run(example, "./echo", stdout=subprocess.PIPE)
        assert "0 [5 2 0]" in result.stdout, result.stdout
    print("Go EchoTest RPC passed", flush=True)

    if os.getenv("P7_MIXED") == "1":
        shutil.rmtree(example / "tars-protocol")
        from reference import extract
        old = extract(root, work, "go", "tars/tools/tars2go")
        legacy = bindir / "tars2go-old"
        run(old, "go", "build", "-o", legacy, ".")
        run(example, legacy, "-module", "EchoTestServer", "-outdir", "tars-protocol",
            "EchoTest.tars", env=legacy_env())
        assert generated.exists()
        run(example, "go", "build", "-mod=mod", "-o", "server-old", ".")
        run(example, "go", "build", "-mod=mod", "-o", "echo-old", "./client")
        for service, caller in [("server", "echo-old"), ("server-old", "echo")]:
            with server(example, endpoint, "./" + service, "-config=EchoTestServer.conf"):
                result = run(example, "./" + caller, stdout=subprocess.PIPE)
                assert "0 [5 2 0]" in result.stdout, result.stdout
            print("Go", caller, "->", service, "passed", flush=True)


def verify_client(cwd, name):
    result = run(cwd, sys.executable, "-u", name, stdout=subprocess.PIPE)
    assert result.stdout.count("ret: 0") == 3 and "'c': 7" in result.stdout, result.stdout
    assert "callback_test: 0" in result.stdout and "'c': 300" in result.stdout, result.stdout


def python_test(work):
    fixtures = root / "protoc/test/compat/p6"
    run(work, "tars2py", fixtures / "Sample.tars", "--dir=rpc")
    run(work, sys.executable, fixtures / "tup_rpc.py",
        env=dict(os.environ, PYTHONPATH=str(work / "rpc")))
    example = work / "HelloServer"
    shutil.copytree(root / "python/example/HelloServer", example,
                    ignore=shutil.ignore_patterns("Test", "__pycache__"))
    endpoint = port()
    conf = example / "Test.HelloServer.config.conf"
    lines = [line for line in conf.read_text().splitlines()
             if not line.strip().startswith(("node=", "locator=", "stat=", "property="))]
    conf.write_text("\n".join(lines).replace("0.0.0.0", "127.0.0.1")
                    .replace("11111", str(endpoint)).replace("16009", str(port())))
    client = example / "HelloClient.py"
    client.write_text(client.read_text().replace("11111", str(endpoint)))
    for tool in ("tars2py", "tars2python"):
        proc = subprocess.run([tool, "--version"], cwd=example, timeout=5,
                              env=dict(os.environ, TARSC_EXECUTABLE=str(work / "missing")), capture_output=True)
        assert proc.returncode != 0
    run(example, "tars2py", "Hello.tars", "--dir=Test")
    generated = example / "Test/Hello.py"
    expected = generated.read_bytes()
    generated.unlink()
    (generated.parent / "__init__.py").write_text("# application-owned")
    run(example, "tars2python", "--dir=Test", "Hello.tars")
    assert generated.read_bytes() == expected
    assert (generated.parent / "__init__.py").read_text() == "# application-owned"
    run(example, sys.executable, "-c", """
from Test.Hello import DataItem, TestReq, HelloPrxCallback
from types import SimpleNamespace
from tars.codec.packet import RequestPacket, ResponsePacket
class Failed(HelloPrxCallback):
    def callback_test_exception(self, code):
        self.code = code
callback = Failed()
request, response = RequestPacket(), ResponsePacket()
request.sFuncName = "test"
response.iRet = -3
callback.onDispatch(SimpleNamespace(request=request, response=response))
assert callback.code == -3
req = TestReq()
req.a = 0
item = DataItem()
item.v = "你好"
req.items.append(item)
req.mt["key"] = item
decoded = TestReq()
decoded.fromBuffer(req.toBuffer())
assert decoded.a == 0 and decoded.b == 1000 and decoded.mt["key"].v == "你好"
assert TestReq.readFromJsonString(req.toJsonString()).items[0].v == "你好"
""")
    if os.getenv("P7_MIXED") == "1":
        old = work / "HelloServer-old"
        shutil.copytree(example, old, ignore=shutil.ignore_patterns("Test", "__pycache__"))
        (old / "Test").mkdir()
        run(old, legacy_tool("LEGACY_TARS2PY"), "--dir=Test", "Hello.tars", env=legacy_env())
        assert (old / "Test/Hello.py").exists()
        for service, caller in [(old, example), (example, old)]:
            with server(service, endpoint, sys.executable, "-u", "HelloServer.py", "--config=" + conf.name):
                verify_client(caller, client.name)
            print("Python", caller.name, "->", service.name, "passed", flush=True)
    with server(example, endpoint, sys.executable, "-u", "HelloServer.py", "--config=" + conf.name):
        verify_client(example, client.name)
        run(example, sys.executable, fixtures / "python_wire.py", str(endpoint),
            env=dict(os.environ, PYTHONPATH=str(example)))
        run(example, sys.executable, "-c", '''
from Test.Hello import *
import threading
done = threading.Event()
class Failure(HelloPrxCallback):
    def callback_add_exception(self, code):
        if code != 0:
            done.set()
proxy = HelloProxy("Test.HelloServer.HelloObj@tcp -h 127.0.0.1 -p %d -t 3000")
cb = Failure()
proxy.async_add(cb, 1, 2)
assert done.wait(8), "missing exception callback"
''' % endpoint)
    print("Python Hello sync, async and error callbacks passed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--language", choices=["go", "python"])
    args = parser.parse_args()
    if os.getenv("TARSC_TEST_GO_MODULE"):
        if os.getenv("P7_MIXED") == "1" or os.getenv("TARSC_EXECUTABLE") or os.getenv("TARSC_BIN"):
            raise SystemExit("Test the packaged defaults without mixed mode or overrides")
    elif not os.environ.get("TARSC_EXECUTABLE"):
        raise SystemExit("Set TARSC_EXECUTABLE to the absolute P4 compiler path")
    with tempfile.TemporaryDirectory() as tmp:
        if args.language != "python":
            go_test(Path(tmp))
        if args.language != "go":
            python_test(Path(tmp))
