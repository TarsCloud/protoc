import contextlib
import hashlib
import os
import re
import shutil
import signal
import socket
import subprocess
import time
from pathlib import Path


SUITE = Path(__file__).resolve().parents[1]
PROTOC = SUITE.parents[1]
ROOT = Path(os.getenv("TARS_ROOT") or PROTOC.parent).resolve()
DOCS = Path(os.getenv("TARS_DOCS_DIR") or ROOT / "docs").resolve()
GUIDE = DOCS / "dev/tarsc"
DEMO = GUIDE / "demo"
LOCAL = ("c", "csharp", "swift", "objc")
RPC = ("go", "cpp", "java", "kotlin", "android", "node", "typescript", "python", "php", "rust")
TIMEOUT = int(os.getenv("TARS_VERIFY_TIMEOUT", "300"))


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def report_failure(cmd, log, reason):
    raise RuntimeError(f"{' '.join(map(str, cmd))} ({reason})\n{log.read_text(errors='replace')[-2500:]}")


@contextlib.contextmanager
def process(cmd, cwd, log, env=None):
    tmp = cwd / ".tmp"
    tmp.mkdir(exist_ok=True)
    env = dict(os.environ if env is None else env, TMPDIR=str(tmp))
    with log.open("w") as out:
        proc = subprocess.Popen(cmd, cwd=cwd, stdout=out, stderr=subprocess.STDOUT,
                                start_new_session=True, env=env)
        try:
            yield proc
        finally:
            stop_group(proc)


def stop_group(proc):
    # The launcher may exit before its Cargo or JVM child. macOS can briefly
    # return EPERM while the last group member exits. Reap it and probe again.
    for sig, delay in ((signal.SIGINT, 4), (signal.SIGTERM, 2), (signal.SIGKILL, 1)):
        deadline = time.monotonic() + delay
        pending = sig
        while time.monotonic() < deadline:
            proc.poll()
            try:
                os.killpg(proc.pid, pending)
                pending = 0
            except ProcessLookupError:
                proc.wait(timeout=5)
                return
            except PermissionError:
                pass
            time.sleep(0.1)
    raise RuntimeError(f"Could not stop process group {proc.pid}")


def execute(cmd, cwd, env=None, expected=None, *, error=None, timeout=TIMEOUT):
    log = cwd / "command.log"
    with process(cmd, cwd, log, env) as proc:
        try:
            status = proc.wait(timeout=timeout)
        except subprocess.TimeoutExpired:
            report_failure(cmd, log, "timeout")
        output = log.read_text(errors="replace")
        if error is not None:
            if status <= 0 or not re.search(error, output):
                report_failure(cmd, log, f"exit={status}, expected error={error}")
            return
        if status or (expected and expected not in output.splitlines()):
            report_failure(cmd, log, f"exit={status}, expected={expected}")


def free_ports(ports):
    for port in ports:
        with socket.socket() as sock:
            sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            try:
                sock.bind(("127.0.0.1", port))
            except OSError as exc:
                raise RuntimeError(f"127.0.0.1:{port} unavailable: {exc}") from exc


@contextlib.contextmanager
def service(target, cwd, cmd=None):
    ports = (10000, 10001) if target == "server" or target.endswith("-server") else (10000,)
    reserved = ports + ((10002,) if target in ("server", "shop") else ())
    free_ports(reserved)
    cmd = cmd or ["bash", DEMO / "run.sh", target]
    log = cwd / "server.log"
    with process(cmd, cwd, log) as proc:
        deadline = time.monotonic() + TIMEOUT
        while proc.poll() is None and time.monotonic() < deadline:
            # The PHP CLI example accepts exactly one connection. Never consume it here.
            if target in ("php-hello", "php-server"):
                marker = "HelloObj ready" if target == "php-hello" else "HelloObj and UserObj ready"
                if marker in log.read_text(errors="replace"):
                    break
            else:
                try:
                    for port in ports:
                        with socket.create_connection(("127.0.0.1", port), timeout=0.3):
                            pass
                    break
                except OSError:
                    pass
            time.sleep(0.15)
        else:
            report_failure(cmd, log, "server failed to start")
        yield
        if target == "php-hello" and proc.wait(timeout=12) != 0:
            report_failure(cmd, log, "PHP server failed")
    free_ports(reserved)


def compiler_path():
    compiler = os.getenv("TARSC_DEMO") or os.getenv("TARSC_EXECUTABLE") or "tarsc"
    binary = shutil.which(compiler)
    require(binary, f"Compiler unavailable: {compiler}")
    return str(Path(binary).resolve())


# The default version string of a source build does not identify its feature set.
RELEASES = {
    "1.1.5": "6950e932e39ae0b3665175103379c3f22164e333",
    "1.1.1": "b17887df64cc099bf1d87799897a19c047545cf5",
    "1.1.0": "ef70e0959007e8a25d085f779890f00a8b4ceeba",
    "1.0.0": "11337a604b4c023a6ce4cc216a27c6db2e1504e4",
    "1.1.0-dev.2": "f289ab1e562439d6fef2057fcb0d0a4e2fdb915a",
}


def has_version(info, version):
    return bool(re.search(r"^(?:版本|Version): " + re.escape(version) + "$", info, re.M))


def baseline():
    binary = Path(compiler_path())
    info = subprocess.check_output([binary, "--version"], text=True, stderr=subprocess.STDOUT, timeout=15)
    digest = hashlib.sha256(binary.read_bytes()).hexdigest()
    selected = os.getenv("TARS_HANDBOOK_BASELINE")
    if not selected:
        selected = next((name for name, commit in RELEASES.items()
                         if commit in info and has_version(info, name)), None)
    # The current release cannot contain its own commit hash. Use the pinned
    # checkout from the matching guide, retaining the original build above.
    if not selected and has_version(info, "1.1.2"):
        guide = GUIDE / "getting-started.md"
        if guide.is_file():
            pin = re.search(r"^git -C protoc checkout --detach ([0-9a-f]{40})$", guide.read_text(), re.M)
            if pin and f"({pin[1]})" in info:
                selected = "1.1.2"
    if selected in ("1.1.0", "1.1.1", "1.1.2", "1.1.5"):
        selected = "current"
    print(f"{info.strip()}\nsha256={digest} baseline={selected or 'unknown'}", flush=True)
    require(selected in (*RELEASES, "current", "1.1.0-dev"),
            "Unknown compiler baseline. Set TARS_HANDBOOK_BASELINE=current, 1.1.2, 1.1.1, 1.1.0, 1.0.0, 1.1.0-dev or 1.1.0-dev.2.")
    return selected


def go_env(cwd, module="example.com/hello"):
    env = dict(os.environ, GOWORK="off")
    sdk = Path(env.get("TARSGO_DIR", ROOT / "go")).resolve()
    execute(["go", "mod", "init", module], cwd, env)
    execute(["go", "mod", "edit", "-replace", f"github.com/TarsCloud/TarsGo={sdk}"], cwd, env)
    return env


def cpp_includes():
    prefix = os.getenv("TARSCPP_INSTALL")
    dirs = [Path(prefix) / "include"] if prefix else [ROOT / "cpp/util/include", ROOT / "cpp/servant"]
    return ["-I" + str(p) for p in dirs]


def java_cp():
    jars = ROOT / "java/examples/tars-native-server/build/install/tars-native-server/lib"
    return os.getenv("TARSJAVA_CP") or os.pathsep.join(str(p) for p in jars.glob("*.jar"))


def javac_path():
    return Path(os.environ["JAVA_HOME"]) / "bin/javac" if os.getenv("JAVA_HOME") else "javac"


def shell_env(cwd):
    # Keep the exact commands in the handbook, including their quoting and PATH lookup.
    tools = cwd / "bin"
    tools.mkdir()
    (tools / "tarsc").symlink_to(compiler_path())
    path = [str(tools)]
    if os.getenv("JAVA_HOME"):
        path.append(str(Path(os.environ["JAVA_HOME"]) / "bin"))
    return dict(os.environ, GOWORK="off", TARSGO_DIR=os.getenv("TARSGO_DIR", str(ROOT / "go")),
                PATH=os.pathsep.join(path + [os.environ["PATH"]]), npm_config_offline="true")


def bash(script):
    return ["bash", "-eo", "pipefail", "-c", script]


@contextlib.contextmanager
def rpc_slot():
    """Serialize loopback examples in this checkout, including nested fault injections."""
    key = "TARS_HANDBOOK_RPC_OWNER"
    if os.environ.get(key) or os.name != "posix":
        yield
        return
    import fcntl
    with Path(__file__).open("rb") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            print("Waiting for handbook RPC ports 10000-10002", flush=True)
            fcntl.flock(lock, fcntl.LOCK_EX)
        os.environ[key] = str(os.getpid())
        try:
            yield
        finally:
            os.environ.pop(key, None)
