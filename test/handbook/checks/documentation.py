import json
import os
import re
import shlex
import shutil
import time
import zipfile
from pathlib import Path

from checks import report
from checks.catalog import catalog
from checks.commerce import commerce
from checks.commands import REQUIRED_COMMANDS, blocks, handbook_commands
from checks.compatibility import versions
from checks.distribution import distribution
from checks.core import (
    DEMO,
    DOCS,
    GUIDE,
    LOCAL,
    RPC,
    baseline,
    bash,
    compiler_path,
    execute,
    require,
    shell_env,
)


def service_contract(cwd, binary):
    # Check semantic identities even on workers without a target SDK.
    execute([binary, "--descriptor_set_out=contract.json", "--include_imports",
             "idl/modules/Service.tars"], cwd)
    files = json.loads((cwd / "contract.json").read_text())["file"]
    methods = [op for file in files for ns in file["namespaces"] if ns["name"] == "App"
               for api in ns.get("interfaces", []) if api["name"] == "Service"
               for op in api.get("operations", []) if op["name"] == "next"]
    require(len(methods) == 1, "Missing Service.next contract")
    method = methods[0]
    params = [(arg["type"].get("resolved_sid"), arg.get("is_out", False))
              for arg in method.get("params", [])]
    require(method.get("return_type", {}).get("resolved_sid") == "App::State" and
            params == [("App::State", False), ("App::Job", True)], "Missing Service.next contract")


def platform_outputs():
    # The five standalone pages and the common inventory describe the same Hello IDL.
    inventories = blocks("others.md", "text")
    quick = (GUIDE / "README.md").read_text()
    for name, prefix in (("android", "gen/android-client/"), ("c", "gen/c/"),
                         ("csharp", "gen/cs/"), ("swift", "gen/swift/"), ("objc", "gen/objc/")):
        command, = blocks(name + ".md", "sh")
        dest = "gen/android/" if name == "android" else prefix
        mode = {"android": "client:", "swift": "models_only:", "objc": "models_only:"}.get(name, "")
        require(f"`{command.strip()}`" in quick and command.strip() == f"tarsc --{name}_out={mode}{dest.rstrip('/')} Hello.tars",
                f"Incorrect {name} guide command")
        files = {line.replace(prefix, dest, 1) for block in inventories for line in block.splitlines()
                 if line.startswith(prefix)}
        require(files, "Missing Hello inventory for " + name)
        yield name + ".md", files


def documentation(cwd):
    handbook_commands()
    platform_files = dict(platform_outputs())
    pages = sorted(GUIDE.rglob("*.md")) + [GUIDE.parent / "tarsc.md"]
    commands = []
    links = 0
    for page in pages + [DOCS / "SUMMARY.md"]:
        text = page.read_text()
        for link in re.findall(r"\]\(([^)#\s]+)", text):
            if "://" in link or (page.name == "SUMMARY.md" and "tarsc" not in link):
                continue
            require((page.parent / link).is_file(), f"{page}: broken link {link}")
            links += 1
        if page.name == "SUMMARY.md":
            continue
        require(text.count("```") % 2 == 0, f"{page}: unclosed code fence")
        if page.name == "versions.md":
            for sdk in ("Java", "Tup"):
                source = sdk.upper() + "_SOURCE"
                commit = re.search(r'git -C "\$' + source + r'" archive ([a-f0-9]{40}) ', text)
                require(commit and f"tar -xzf Tars{sdk}-{commit[1][:7]}.tar.gz" in text,
                        f"Tars{sdk} archive name must match its source commit")
            # Managed operations are tested separately with an isolated HOME.
            text = re.sub(r"```bash\n.*?```|`tarsc (?:install|uninstall|check-update|upgrade|update-lock)[^`]*`",
                          "", text, flags=re.S)
        if page.name == "defaults.md":
            # Node executes the unmodified setup with a conflicting PATH. Here
            # exercise the same arguments with the selected baseline binary.
            text = text.replace('"${TARSC_DEMO:-${TARSC_EXECUTABLE:-tarsc}}" ', "tarsc ")
        lines = re.findall(r"(?:^[ \t]*|`)(tarsc [^\n`]+)", text, re.M)
        for line in lines:
            if line in ("tarsc --compat=旧命令名", "tarsc [选项] <文件.tars>..."):
                continue
            # The capability table lists the tool entry point without an input.
            # Exercise that exact prefix with the model named above the table.
            if page.name == "capabilities.md" and line == "tarsc --cpp_out=gen":
                line += " Hello.tars"
            if page.name == "migration.md" and line == "tarsc --cpp_out=gen $<":
                # make_checks runs the actual recipe. Retain the legacy adapter probe too.
                line = "tarsc --compat=tars2cpp --dir=legacy/cpp Hello.tars"
            commands.append((page.name, line.strip()))
    # An accidentally deleted or misspelled command must not silently reduce coverage.
    for name, minimum in REQUIRED_COMMANDS.items():
        require(sum(page == name for page, _ in commands) >= minimum, f"{name}: missing tarsc command")
    for page, idl in (("quickstart.md", "Hello.tars"), ("types.md", "UserService.tars"), ("idl.md", "Lookup.tars")):
        require(blocks(page, "cpp")[0] == (GUIDE / idl).read_text(), f"{page}: {idl} differs")
        shutil.copy(GUIDE / idl, cwd)
    shutil.copytree(GUIDE / "idl", cwd / "idl")
    for file, code in zip(("idl/Common.tars", "Item.tars"), blocks("examples.md", "cpp")):
        (cwd / file).write_text(code)
    (cwd / "args.txt").write_text(blocks("command.md", "text")[0])
    handwritten = cwd / "src/main/java/testapp/User.java"
    handwritten.parent.mkdir(parents=True)
    handwritten.write_text("// keep\n")
    binary = compiler_path()
    service_contract(cwd, binary)
    manifests = 0
    for page in pages:
        pattern = r"```sh\n(tarsc [^`]+)```\n\n仅生成 Hello.tars 时的文件清单如下。\n\n```text\n([^`]+)```"
        for code, manifest in re.findall(pattern, page.read_text()):
            manifests += 1
            dest = cwd / f"output-{manifests}"
            dest.mkdir()
            shutil.copy(GUIDE / "Hello.tars", dest)
            for line in code.splitlines():
                if line.startswith("tarsc "):
                    execute([binary, *shlex.split(line)[1:]], dest)
            actual = sorted(str(f.relative_to(dest)) for f in dest.rglob("*")
                            if f.is_file() and f.parent != dest and ".tmp" not in f.relative_to(dest).parts)
            require(actual == manifest.splitlines(), f"{page}: output changed: {actual}")
    require(manifests == len(LOCAL + RPC), f"Only {manifests} output lists found")
    profile = baseline()
    delivery, = [b for b in blocks("advanced.md", "sh") if "--descriptor_set_out=service.json" in b]
    # This workflow has two publishers. Run both before the consumers, then
    # repeat on a machine with no source tree in the working directory.
    commands = [(page, line) for page, line in commands
                if not (page == "advanced.md" and line in delivery.splitlines())]
    team_pages = ("commerce.md", "multi-team.md")
    team_count = sum(page in team_pages for page, _ in commands)
    commands = [(page, line) for page, line in commands if page not in team_pages]
    delivery_count = 0
    if profile == "current":
        catalog(cwd / "catalog")
        report.step("independent team delivery")
        commerce(cwd / "commerce")
        work = cwd / "publish"
        shutil.copytree(cwd / "idl", work / "idl")
        env = shell_env(work)
        publish, consume = delivery.splitlines()[:2], delivery.splitlines()[2:]
        execute(bash("\n".join(publish)), work, env)
        shutil.rmtree(work / "idl")
        execute(bash("\n".join(consume)), work, env)
        require((work / "service.d").read_text().startswith("service.json:"), "Missing descriptor target")
        require((work / "sdk.d").read_text().split(":", 1)[1].replace("\\", "").split() ==
                ["service.json", "client.json"], "Incorrect SDK dependencies")
        require({f.name for f in (work / "gen/model").rglob("*.py")} ==
                {"App.py", "__init__.py"}, "Selected model should not publish other modules")
        # A real Make consumer must not need the original IDL. Test both
        # publisher inputs independently, even when the generated bytes match.
        target = "gen/sdk/Client/Client.py"
        (work / "Makefile").write_text(f"include sdk.d\n{target}:\n\t{consume[0]}\n")
        for source in ("service.json", "client.json"):
            execute(["make", target], work, env)
            require("--python_out" not in (work / "command.log").read_text(), "Unexpected SDK rebuild")
            time.sleep(1.05)
            (work / source).touch()
            execute(["make", target], work, env)
            require("--python_out=gen/sdk" in (work / "command.log").read_text(), f"Make ignored {source}")
        delivery_count = len(delivery.splitlines()) + team_count
    if profile != "current":
        report.skip("split modules and name collisions", "requires current generators")
        commands = [(page, line) for page, line in commands if not
                    (page in ("multi-file.md", "defaults.md", "go.md") and ("idl/modules/" in line or "cycle.json" in line or "entry.json" in line or line.startswith("tarsc merge -I") or line.endswith(" All.tars")))]
    legacy = profile == "1.0.0"
    if legacy:
        report.skip("case and tars2case", "not available in 1.0.0")
        print("1.0.0 does not provide case. Checking merge and the remaining commands.", flush=True)
        commands = [(page, line) for page, line in commands if not
                    line.startswith(("tarsc case ", "tarsc --compat=tars2case "))]
    require(blocks("advanced.md", "text")[0] == (GUIDE / "orders.args").read_text(), "orders.args differs")
    # Cross-check the language cheat sheet against the commands used for the manifests.
    reference = dict(re.findall(r"^\| \[(.*?)\]\(.*?\) \| `(tarsc [^`]+)`", (GUIDE / "README.md").read_text(), re.M))
    require(len(reference) == 14, "Missing language in README.md")
    targets = ("cpp", "go", "java", "kotlin", "node", "typescript", "python", "php", "rust",
               "android", "c", "csharp", "swift", "objc")
    for (label, command), target in zip(reference.items(), targets):
        require(f"--{target}_out=" in command, f"Wrong output for {label}")
    schema = {page: line for page, line in commands if "--descriptor_set_out=" in line}
    checked = set()
    for index, (page, line) in enumerate(commands):
        dest = cwd / f"case-{index}"
        dest.mkdir()
        for src in ("Hello.tars", "UserService.tars", "Item.tars", "args.txt"):
            shutil.copy(cwd / src, dest)
        for name in ("Defaults.tars", "Fields.tars", "Virtual.tars", "Lookup.tars", "orders.args"):
            shutil.copy(GUIDE / name, dest)
        shutil.copytree(cwd / "idl", dest / "idl")
        if "--plugin=" in line:
            (dest / "demo").mkdir()
            plugin = dest / "demo/list-inputs.py"
            shutil.copy(DEMO / plugin.name, plugin)
            plugin.chmod(0o755)
        if line.endswith(" All.tars"):
            merge, = [cmd for name, cmd in commands if name == page and cmd.startswith("tarsc merge --out=All.tars ")]
            execute([binary, *shlex.split(merge)[1:]], dest)
        if line.endswith(" merged.tars"):
            merge = next(cmd for _, cmd in commands if cmd.startswith("tarsc merge --out=merged.tars idl/orders/"))
            execute([binary, *shlex.split(merge)[1:]], dest)
        if page == "evolution.md":
            versions(dest)
        if page == "java.md":
            shutil.copytree(cwd / "src", dest / "src")
        try:
            if "--descriptor_set_in" in line:
                execute([binary, *shlex.split(schema[page])[1:]], dest)
            execute([binary, *shlex.split(line)[1:]], dest)
            if page in platform_files:
                actual = {p.relative_to(dest).as_posix() for p in (dest / "gen").rglob("*") if p.is_file()}
                require(actual == platform_files[page], f"{page}: wrong platform outputs {actual}")
            if page == "advanced.md" and "gen/hello.jar" in line:
                jar = next(b for b in blocks(page, "sh") if line in b)
                require(jar.splitlines()[1:] == ["jar tf gen/hello.jar"], "Incorrect jar command")
                with zipfile.ZipFile(dest / "gen/hello.jar") as archive:
                    require("testapp/User.java" in archive.namelist(), "Missing Java source")
                if shutil.which("jar"):
                    execute(shlex.split(jar.splitlines()[1]), dest, expected="testapp/User.java")
            if page == "advanced.md" and "--plugin=" in line:
                plugin_block = blocks("advanced.md", "sh")[-1]
                execute(bash(plugin_block), dest, shell_env(dest))
                require((dest / "gen/plugin/inputs.txt").read_text().splitlines() ==
                        ["Hello.tars", "UserService.tars"], "Incorrect plugin input list")
            if page == "advanced.md" and "--descriptor_set_in" in line:
                schema_data = json.loads((dest / "orders.json").read_text())
                names = {"Base", "Buyer", "ErrorCode", "Order", "OrderService"}
                files = {Path(f["name"]).stem: f for f in schema_data["file"]}
                require(set(files) == names and schema_data["format_version"] == "1.0", "Incomplete schema")
                ops = files["OrderService"]["namespaces"][0]["interfaces"][0]["operations"]
                lookup = next(op for op in ops if op["name"] == "getOrder")
                require(lookup["params"][0]["is_route_key"] and lookup["params"][1]["is_out"], "Lost parameter metadata")
                require({p.stem for p in (dest / "gen/from-schema").glob("*.h")} == names, "Missing headers")
            if page == "routing.md" and "--java_out" in line:
                require("@TarsRouteKey" in (dest / "gen/java/store/LookupPrx.java").read_text(), "Missing Java route key")
                require("notifyRouteKey(" in (dest / "gen/kt/store/LookupServantDispatcher.kt").read_text(), "Missing Kotlin route key")
            if page == "java.md":
                require((dest / handwritten.relative_to(cwd)).read_text() == "// keep\n",
                        "Maven example overwrote User.java")
            if page == "options.md":
                option_effects(line, dest / "gen")
            if page == "multi-file.md" and line.endswith(" All.tars"):
                for path in ("go/app/All.go", "cs/App/All.cs", "php/App/All.php",
                             "objc/AppAll.h", "swift/App/AppTypes.swift"):
                    source = (dest / "gen/merged" / path).read_text()
                    require(all(name in source for name in ("State", "Job", "Batch")), f"Incomplete merge: {path}")
            if page == "multi-file.md" and "gen/models" in line:
                require("struct Orders_Pair" in (dest / "gen/models/Orders/Orders_OrdersTypes.swift").read_text(),
                        "Missing Swift namespaced models")
            check_outputs(page, line, dest, checked)
            if page == "tools.md" and "--dir=" in line:
                folder = dest / next(a.split("=", 1)[1] for a in line.split() if a.startswith("--dir="))
                if "--web" in line:
                    require("hello" in json.loads((folder / "Hello.json").read_text()), "Missing web method")
                elif "--json" in line:
                    require("name" in json.loads((folder / "hello.case").read_text()), "Missing input")
                    require((folder / "hello.desc").is_file(), "Missing .desc")
                else:
                    require("int|string" in (folder / "hello.case").read_text(), "Invalid case")
            if page == "routing.md" and "--cpp_out=gen/cpp" in line and profile in ("current", "1.1.0-dev.2"):
                header = (dest / "gen/cpp/Lookup.h").read_text()
                require("operator<(" in header and header.count("STATUS_GRID_KEY") == 4, "Check C++ keys")
        except (RuntimeError, ValueError, OSError) as exc:
            raise RuntimeError(f"{page}: {line}\n{exc}") from exc
    require(checked == set(OUTPUTS), f"Missing checks: {set(OUTPUTS) - checked}")
    managed = report.current_case("managed compiler switching")
    distribution(cwd, binary, managed)
    report.step("installation and Make")
    install_smoke(cwd, binary)
    make_checks(cwd, binary)
    print(f"{len(pages)} pages, {links} links, {len(commands) + delivery_count} command examples", flush=True)


def make_checks(cwd, binary):
    tools = cwd / "tools"
    tools.mkdir()
    (tools / "tarsc").symlink_to(binary)
    env = dict(os.environ, PATH=str(tools) + os.pathsep + os.environ["PATH"])
    (cwd / "Makefile").write_text(blocks("examples.md", "makefile")[0])
    env.pop("TARSC", None)
    env.pop("IDL_COMPILER", None)
    if baseline() == "current":
        module_make(cwd, env)
    incremental(cwd, env)
    recipe, = blocks("migration.md", "makefile")
    (cwd / "Makefile").write_text(recipe)
    (cwd / "gen/Hello.h").unlink(missing_ok=True)
    execute(["make"], cwd, env)
    require((cwd / "gen/Hello.h").is_file(), "Missing migrated header")
    old = tools / "legacy"
    old.write_text('#!/bin/sh\nset -eu\necho invoked > rollback.marker\nexec tarsc --compat=tars2cpp "$@"\n')
    old.chmod(0o755)
    rollback = re.search(r"`(make [^`]*IDL_COMPILER=[^`]+)`", (GUIDE / "migration.md").read_text())
    if "tarsc --cpp_out=gen $<" in recipe:
        # The current guide uses a direct invocation. Keep the former
        # overridable Make rule as a backward-compatibility fixture.
        (cwd / "Makefile").write_text("IDL_COMPILER ?= tarsc --compat=tars2cpp\n"
                                     "gen/Hello.h: Hello.tars\n\t$(IDL_COMPILER) --dir=gen $<\n")
        args = ["make", "-B", "IDL_COMPILER=legacy"]
    else:
        require(rollback, "Missing Make rollback command")
        args = shlex.split(rollback.group(1))
    execute(["IDL_COMPILER=legacy" if a.startswith("IDL_COMPILER=") else a for a in args], cwd, env)
    require((cwd / "rollback.marker").exists(), "Rollback did not invoke the selected compiler")


OUTPUTS = {
    ("advanced.md", "@orders.args"): "gen/order headers/OrderService.h",
    ("advanced.md", "--descriptor_set_in"): "gen/from-schema/OrderService.h",
    ("advanced.md", "--plugin="): "gen/plugin/inputs.txt",
    ("advanced.md", "--tars_path="): "gen/virtual/Virtual.h",
    ("tools.md", "--cpp_out=gen/merged"): "gen/merged/merged.h",
    ("options.md", "--java_out="): "gen/jclient/com/demo/HelloPrx.java",
    ("options.md", "--kotlin_out="): "gen/kclient/com/demo/HelloPrx.kt",
    ("quickstart.md", "--python_out="): "gen/python/TestApp/Hello.py",
    ("java.md", "target/generated-sources"): "target/generated-sources/tars/testapp/User.java",
    ("command.md", "--descriptor_set_in"): "gen/schema/Hello.h",
    ("command.md", "@args.txt"): "gen/cpp/Hello.h",
    ("quickstart.md", "--manifest_out"): "gen/files.json",
    ("multi-file.md", "--manifest_out"): "gen/query/files.json",
    ("multi-file.md", "--csharp_out=gen/query/cs"): "gen/query/cs/QueryApp/QueryPrx.cs",
    ("multi-file.md", "--go_out=gen/go"): "gen/go/queryapp/Query.go",
    ("multi-file.md", "--dependency_out"): "gen/query/query.d",
}


def check_outputs(page, line, dest, checked):
    for key, path in OUTPUTS.items():
        if key[0] != page or key[1] not in line:
            continue
        data = (dest / path).read_text()
        require(data, f"Empty output: {path}")
        if path.endswith(".json"):
            files = json.loads(data)["files"]
            actual = {str(p.relative_to(dest)) for p in (dest / "gen").rglob("*")
                      if p.is_file() and p.name != "files.json"}
            require(len(files) == len(actual) and set(files) == actual, "Invalid manifest")
            if page == "multi-file.md":
                require({"gen/query/cpp/Query.h", "gen/query/java/base/Meta.java",
                         "gen/query/java/shared/User.java", "gen/query/java/queryapp/QueryPrx.java"} <= actual,
                        "Missing multi-file generated types")
                checked.add(key)
                continue
            count, = re.findall(r"可看到 (\d+) 个文件", (GUIDE / "quickstart.md").read_text())
            require(int(count) == len(files), "Incorrect quickstart file count")
            tree = blocks("quickstart.md", "text")[0].splitlines()
            stack = [tree[0]]
            shown = []
            for line in tree[1:]:
                entry = re.fullmatch(r"((?:│   |    )*)[├└]── (.+)", line)
                require(entry, "Incorrect quickstart file tree")
                prefix, name = entry.groups()
                depth = len(prefix) // 4 + 1
                stack = stack[:depth]
                require(len(stack) == depth, "Incorrect quickstart indentation")
                if name.endswith("/"):
                    stack.append(name)
                else:
                    shown.append("".join(stack) + name)
            require(sorted(shown) == sorted([*files, path]), "Incorrect quickstart file tree")
        if path.endswith("Query.go"):
            require("example.com/hello/gen/go/shared" in data, "Invalid Go import")
        if path.endswith(".d"):
            require(all(name in data for name in ("Base.tars", "User.tars", "Query.tars")),
                    "Missing transitive dependency")
        checked.add(key)


def incremental(cwd, env):
    # Record actual invocations, even when generated bytes and timestamps do not change.
    wrapper = cwd / "tools/record"
    wrapper.write_text('#!/bin/sh\nset -eu\nfor arg do last=$arg; done\necho "$last" >> calls\nexec tarsc "$@"\n')
    wrapper.chmod(0o755)
    common, item = "idl/Common.tars", "Item.tars"

    def build(*expected):
        log = cwd / "calls"
        log.write_text("")
        execute(["make", "TARSC=record"], cwd, env)
        require(sorted(log.read_text().splitlines()) == sorted(expected),
                f"Expected rebuild of {expected}, got {log.read_text()!r}")
        for path in ("build/Common.h", "build/Item.h", "build/Item.d"):
            require((cwd / path).is_file(), f"Missing {path}")

    build(common, item)
    build()
    for file, targets in ((common, (common, item)), (item, (item,))):
        # GNU Make on older platforms compares whole seconds.
        time.sleep(1.05)
        with (cwd / file).open("a") as src:
            src.write("\n// incremental build\n")
        build(*targets)
    (cwd / "build/Item.d").unlink()
    build(item)
    (cwd / "build/Item.h").unlink()
    build(item)


def install_smoke(cwd, binary):
    local = cwd / "local"
    for action in ("install", "uninstall"):
        execute([binary, action, "--prefix", local], cwd)
        installed = local / "bin/tarsc"
        if action == "install":
            execute([installed, "--version"], cwd)
            execute([installed, "--cpp_out=installed", "Hello.tars"], cwd)
            require((cwd / "installed/Hello.h").is_file(), "Installed compiler did not generate code")
        else:
            require(not installed.exists(), "Uninstall left the executable in place")

def option_effects(line, gen):
    if "--cpp_out=" in line:
        body = (gen / "models/Hello.h").read_text()
        require("struct User" in body and "HelloProxy" not in body and "writeToJson" not in body,
                "Incorrect C++ model or JSON mode")
    if "--java_out=" in line or "--kotlin_out=" in line:
        java = "--java_out=" in line
        folder = gen / ("jclient" if java else "kclient") / "com/demo"
        ext = ".java" if java else ".kt"
        require({f.name for f in folder.iterdir()} ==
                {n + ext for n in ("User", "HelloPrx", "HelloPrxCallback", "HelloPrxProxy")},
                "Unexpected client files")
        if not java:
            require("suspend fun" not in (folder / "HelloPrx.kt").read_text(), "Coroutine flag ignored")
    if "--android_out=" in line:
        folder = gen / "mobile/org/example/Demo"
        require("ArrayList<String> tags" in (folder / "UserInfo.java").read_text()
                and (folder / "UserServicePrx.java").exists(), "Android list/client option ignored")
    if "--node_out=" in line:
        require("interface HelloProxy" in (gen / "js/HelloProxy.d.ts").read_text(), "Missing declaration")
    if "--typescript_out=" in line:
        require("id: string;" in (gen / "ts/UserServiceProxy.ts").read_text(), "Missing string ID")
    if "--python_out=" in line:
        require((gen / "pkg/Hello.py").exists() and (gen / "pkg/__init__.py").exists(), "Missing flat package")


def module_make(cwd, env, *, compile_cpp=False):
    from checks.core import cpp_includes

    unified, split = blocks("multi-file.md", "makefile")
    (cwd / "Makefile.modules").write_text(unified)
    (cwd / "Makefile.split").write_text(split)
    rates = cwd / "idl/build/Rates.tars"
    dep = cwd / "gen/headers/modules.d"
    (cwd / "invoice.cpp").write_text('#include "Service.h"\nBilling::Invoice invoice;\n')

    def build(changed, *args, separate=False):
        mode = "split" if separate else "modules"
        execute(["make", "-f", "Makefile." + mode, *args], cwd, env)
        log = (cwd / "command.log").read_text()
        require(("--cpp_out=" in log) == changed, f"Incorrect incremental build: {log}")
        app, common = ("business", "public") if separate else ("headers", "headers")
        paths = [f"gen/{common}/Rates.h", f"gen/{app}/App.h", f"gen/{app}/Service.h"]
        require(all((cwd / f).is_file() for f in paths), "Missing multi-file build output")
        if compile_cpp:
            execute([os.getenv("CXX", "c++"), "-std=c++17", "-fsyntax-only", f"-Igen/{app}",
                     f"-Igen/{common}", *cpp_includes(), "invoice.cpp"], cwd)

    build(True)
    targets, inputs = dep.read_text().split(":", 1)
    require(set(targets.split()) == {"gen/headers/" + stem + ".h" for stem in ("App", "Service", "Rates")} and
            all(name in inputs for name in ("App.tars", "Service.tars", "Rates.tars")), "Incomplete Make dependencies")
    build(False)
    dep.unlink()
    build(True)
    build(True, separate=True)
    build(False, separate=True)
    time.sleep(1.05)
    rates.write_text(rates.read_text().replace("33", "45"))
    build(True, "gen/headers/Service.h")
    build(True, separate=True)
    for directory in ("public", "headers"):
        header = cwd / "gen" / directory / "Rates.h"
        require("45" in header.read_text(), "Stale public header")
        header.unlink()
        build(True, separate=directory == "public")
    dep.with_name("App.h").unlink()
    build(True)
    dep.unlink()
    dep.with_name("Service.h").unlink()
    build(True)
    build(False)
