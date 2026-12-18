import json
import os
import re
import shlex
import shutil
import time
from pathlib import Path

from checks.commerce import commerce
from checks.commands import blocks, demo_install, generate_page, multi_file_commands, npm_commands, snippet
from checks.core import (
    DEMO,
    GUIDE,
    ROOT,
    SUITE,
    baseline,
    bash,
    compiler_path,
    cpp_includes,
    execute,
    go_env,
    java_cp,
    javac_path,
    require,
    service,
    shell_env,
)


def build(cwd):
    java = cwd / "java"
    shutil.copytree(ROOT / "java", java, ignore=shutil.ignore_patterns(".git", ".gradle", "build", ".kotlin"))
    env = dict(os.environ, TARS_ROOT=str(cwd))
    for key in ("TARSC_EXECUTABLE", "TARSC_BIN"):
        env.pop(key, None)
    m2 = "-Dmaven.repo.local=" + str(cwd / "m2")
    run = ["./gradlew", "--no-daemon", m2]
    if env.get("TARS_GRADLE_OFFLINE") == "1":
        run.append("--offline")
    execute(["sh", "scripts/install-tarsc.sh", "--resolve"], java, env)
    execute([*run, ":examples:tars-native-server:installDist", ":tars-android:jar", ":tars-codec:jar",
             ":tars-android:test", ":tars-android:offlineZip", ":interop:checkKotlinRpc",
             ":tars-common-api:publishToMavenLocal", ":tars-netty:publishToMavenLocal",
             ":tars-core:publishToMavenLocal"], java, env)
    execute(["bash", SUITE / "verify-jvm.sh", m2], cwd, env, "PASS Java SDK lock and Maven")


def multi_file(cwd):
    shutil.copytree(GUIDE / "idl", cwd / "idl")
    generate_page("multi-file.md", cwd, skip_modules=True)
    go, python = multi_file_commands()
    env = go_env(cwd)
    for command in go:
        execute(command, cwd, env)
    if baseline() == "current":
        from checks.documentation import module_make
        module_make(cwd, shell_env(cwd), compile_cpp=True)
        commerce(cwd / "commerce", runtime=True)
    query = cwd / "gen/query"
    path, interpreter, *args = python
    (cwd / args[0]).write_text(snippet("multi-file.md", "query"))
    execute(["bash", "-ec", 'exec "$@" >query.out', "query",
             os.getenv("TARSPYTHON_BIN") or interpreter, *args], cwd,
            dict(os.environ, PYTHONPATH=path.split("=", 1)[1], PYTHONOPTIMIZE="0"))
    require((cwd / "query.out").read_text() == "42 trace-001\n", "Incorrect multi-file Python output")
    (cwd / "check.cpp").write_text('#include "Query.h"\n')
    execute([os.getenv("CXX", "c++"), "-std=c++17", "-fsyntax-only", "-Igen/query/cpp",
             *cpp_includes(), "check.cpp"], cwd)
    execute([javac_path(), "-proc:none", "-cp", java_cp(), "-d", "classes",
             *(query / "java").rglob("*.java")], cwd)


def with_node(cwd, block):
    packages = npm_commands(block)
    require(not (cwd / "node_modules").exists(), "Expected a clean Node project")
    for line in block.splitlines():
        if line.startswith("npm "):
            execute([*shlex.split(line), "--ignore-scripts", "--no-audit", "--no-fund"], cwd,
                    dict(os.environ, npm_config_prefer_offline="true", NODE_PATH=""))
    for name, version in packages.items():
        actual = json.loads((cwd / "node_modules" / name / "package.json").read_text())["version"]
        require(actual == version or actual.startswith(version + "."), f"{name} expected {version}, got {actual}")
    return "\n".join(line for line in block.splitlines() if not line.startswith("npm "))


def orders(cwd):
    setup, server, client, cpp, java, ts = blocks("orders.md", "sh")
    env = shell_env(cwd)
    shutil.copytree(GUIDE / "idl/orders", cwd / "idl/orders")
    shutil.copytree(DEMO / "orders", cwd / "demo/orders")
    execute(bash(setup + '\npwd -P'), cwd, env)
    work = Path((cwd / "command.log").read_text().splitlines()[-1]).resolve()
    require(work.is_relative_to((cwd / ".tmp").resolve()), f"Expected mktemp workspace in {cwd}, got {work}")
    compile_cmd, start = server.rstrip().rsplit("\n", 1)
    execute(bash(compile_cmd), work, env)
    shutil.copy(SUITE / "fixtures/orders.go.in", work / "boundaries.go")
    execute(["go", "build", "-mod=mod", "-o", "boundaries", "boundaries.go"], work, env)
    with service("shop", work, shlex.split(start)):
        for _ in range(2):
            execute(bash(client), work, env, "42 小林 1990 app")
            lines = (work / "command.log").read_text().splitlines()
            output = blocks("orders.md", "text")[0].strip().splitlines()
            require(output == ["42 小林 1990 app", "page 43", "missing -2"] and
                    [line for line in lines if line in output] == output, "Incorrect order output")
        execute(["./boundaries"], work, env, "order boundaries OK")
        if not env.get("TARSCPP_INSTALL"):
            # Expose source-tree headers and libraries using the documented SDK layout.
            prefix = cwd / "sdk"
            includes = prefix / "include"
            includes.mkdir(parents=True)
            for parent in (ROOT / "cpp/util/include", ROOT / "cpp/servant"):
                for child in parent.iterdir():
                    if child.is_dir() and not (includes / child.name).exists():
                        (includes / child.name).symlink_to(child)
            default = ROOT / "cpp/build-tarsc"
            if not (default / "lib/libtarsservant.a").is_file():
                default = ROOT / "cpp/build"
            (prefix / "lib").symlink_to(Path(os.getenv("TARSCPP_BUILD_DIR", default)) / "lib")
            env["TARSCPP_INSTALL"] = str(prefix)
        for script in (cpp, java, with_node(work, ts)):
            execute(bash(script), work, env, "42 小林 1990")
            require("missing -2" in (work / "command.log").read_text().splitlines(),
                    "Missing cross-language NOT_FOUND")


def projects(cwd):
    binary = compiler_path()
    for name in ("Hello.tars", "UserService.tars"):
        shutil.copy(GUIDE / name, cwd)
    shutil.copytree(DEMO / "cmake", cwd, dirs_exist_ok=True)
    env = shell_env(cwd)
    configure, build_cmd = blocks("build.md", "sh")[0].strip().splitlines()
    execute(bash(configure), cwd, env)
    execute(bash(build_cmd), cwd, env)
    header = cwd / "build/gen/Hello.h"
    original = header.stat().st_mtime_ns
    time.sleep(1.05)
    execute(bash(build_cmd), cwd, env)
    require(header.stat().st_mtime_ns == original, "CMake regenerated unchanged input")
    idl = cwd / "Hello.tars"
    old = idl.read_text()
    idl.write_text(old.replace("1 require string name;", "1 require string name; 2 optional int revision;"))
    execute(bash(build_cmd), cwd, env)
    require("revision" in header.read_text(), "CMake ignored changed IDL")
    idl.write_text(old)
    header.unlink()
    execute(bash(build_cmd), cwd, env)
    require("revision" not in header.read_text(), "Stale CMake output")
    (cwd / "src/bin").mkdir(parents=True)
    for name in ("server.rs", "client.rs"):
        shutil.copy(DEMO / name, cwd / "src/bin")
    (cwd / "sdk").symlink_to(Path(os.getenv("TARSRUST_DIR", ROOT / "rust")).resolve())
    (cwd / "Cargo.toml").write_text((DEMO / "Cargo.toml.in").read_text().replace("@RUST@", "sdk"))
    rust, start = blocks("rust.md", "sh")[-1].rstrip().rsplit("\n", 1)
    execute(bash(rust), cwd, env)
    rust_client = re.search(r"另一终端执行 `(cargo run [^`]+)`", (GUIDE / "rust.md").read_text())
    require(rust_client, "Missing Cargo client command")
    with service("rust-server", cwd, shlex.split(start)):
        execute(shlex.split(rust_client.group(1)), cwd, expected="Hello, Tars 42")
    for name in ("client.ts", "tsconfig.json"):
        shutil.copy(DEMO / name, cwd)
    ts = with_node(cwd, blocks("typescript.md", "sh")[-1])
    with service("server", cwd):
        execute(bash(ts), cwd, env, "Hello, Tars 42")
    require((cwd / "dist/client.js").is_file(), "Missing compiled TS client")
    prefix = cwd / "demo-deps"
    prefix.mkdir()
    execute(bash(demo_install()), cwd,
            dict(os.environ, NODE_TEST_ROOT=str(prefix), npm_config_prefer_offline="true", NODE_PATH=""))
    with service("server", cwd):
        for lang in ("node", "typescript"):
            execute(["bash", DEMO / "run.sh", lang], cwd, dict(env, NODE_TEST_ROOT=str(prefix), NODE_PATH=""),
                    "Hello, Tars 42")
    (cwd / "package.json").write_text(blocks("nodejs.md", "json")[0])
    (cwd / "check.cjs").write_text(snippet("nodejs.md", "node-model"))
    (cwd / "tools").mkdir()
    (cwd / "tools/tarsc").symlink_to(binary)
    env = dict(os.environ, PATH=str(cwd / "tools") + os.pathsep + os.environ["PATH"])
    for script in ("generate", "check:types"):
        execute(["npm", "run", script], cwd, env)
