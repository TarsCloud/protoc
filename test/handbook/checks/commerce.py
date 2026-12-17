"""Run the publishing and consuming sides of commerce.md in separate trees."""
import json
import os
import re
import shlex
import shutil
import time
import zipfile
from pathlib import Path

from checks.commands import blocks
from checks.teams import check_owners, publish_teams, consume_teams
from checks.core import DEMO, GUIDE, ROOT, SUITE, bash, cpp_includes, execute, go_env, java_cp, javac_path, require, shell_env


def commerce(cwd, *, runtime=False):
    page = "commerce.md"
    publish, consume, build, run, other, js = blocks(page, "sh")
    for line in js.splitlines():
        for lang in ("node", "typescript"):
            option, = [arg for arg in shlex.split(line) if arg.startswith("--" + lang + "_out=")]
            require("long_type=string" in option.split(":")[0].split(","), f"Missing {lang} long_type=string")
    cwd.mkdir()
    env = shell_env(cwd)
    tree = cwd / "idl/commerce"
    shutil.copytree(GUIDE / "idl/commerce", tree)
    require(blocks(page, "text") == [(tree / "all.args").read_text()], "Incorrect team inputs")
    execute(bash(publish), cwd, env)
    schema = cwd / "commerce.json"
    check_owners(cwd, tree, schema)
    names = {f["name"] for f in json.loads(schema.read_text())["file"]}
    require(len(names) == 9 and names == {p.relative_to(tree).as_posix() for p in tree.rglob("*.tars")},
            "Missing team IDL")
    if not runtime:
        deps = (cwd / "commerce.d").read_text().split(":", 1)[1].replace("\\", "").split()
        require(len(deps) == 14 and {(cwd / p).resolve() for p in deps} ==
                {p.resolve() for p in tree.rglob("*") if p.suffix in (".tars", ".args")}, "Incomplete team dependencies")
        (cwd / "Makefile").write_text(blocks(page, "makefile")[0])
        for changed in ("account/inputs.args", "common/Money.tars", "all.args"):
            execute(["make", "commerce.json"], cwd, env)
            require("--descriptor_set_out" not in (cwd / "command.log").read_text(), "Unnecessary rebuild")
            time.sleep(1.05)
            (tree / changed).touch()
            execute(["make", "commerce.json"], cwd, env)
            require(publish.strip() in (cwd / "command.log").read_text(), f"Make ignored {changed}")
    independent = publish_teams(cwd, env)
    shutil.rmtree(cwd / "idl")
    consume_teams(cwd, env, independent, runtime)
    execute(bash(consume + other + js), cwd, env)
    for path in ("java/payments/Receipt.java", "kotlin/payments/Receipt.kt", "android/prx/Payments/PaymentServicePrx.java",
                 "php/Payments/PaymentTypes.php", "rust/PaymentTypes.rs", "cs/Payments/PaymentTypes.cs",
                 "c/PaymentTypes.c", "swift/Payments/Payments_PaymentTypesTypes.swift", "objc/PaymentsPaymentTypes.m",
                 "node/PaymentServiceProxy.js", "node/OrderTypesTars.js", "ts/PaymentServiceProxy.ts", "ts/OrderTypesTars.ts"):
        require((cwd / "sdk" / path).is_file(), f"Missing commerce SDK file: {path}")
    require({p.stem for p in (cwd / "report").rglob("*.py")} ==
            {"AccountTypes", "OrderTypes", "Money", "__init__"}, "Incorrect report subset")
    require({p.relative_to(cwd / "report").as_posix() for p in (cwd / "report").rglob("*.py")} ==
            {p.relative_to(cwd / "v2/report").as_posix() for p in (cwd / "v2/report").rglob("*.py")},
            "Standalone and combined SDK subsets differ")
    if runtime:
        header_pair(cwd, env, "cpp")
        go_env(cwd)
        require(build.splitlines() == ["go build -mod=mod ./sdk/go/...", "go test -mod=mod ./sdk/go/..."],
                "Incorrect team Go commands")
        execute(bash(build), cwd, env)
        (cwd / "headers.cpp").write_text(''.join(f'#include "{team}Service.h"\n'
                                                  for team in ("Account", "Order", "Payment")))
        execute([os.getenv("CXX", "c++"), "-std=c++17", "-fsyntax-only", "-Isdk/cpp",
                 *cpp_includes(), "headers.cpp"], cwd)
        if os.getenv("NODE_TEST_ROOT"):
            (cwd / "node_modules").symlink_to(Path(os.environ["NODE_TEST_ROOT"]).resolve() / "node_modules")
            exchange(cwd, "node", python=True)
        isolated = cwd / "consumer"
        isolated.mkdir()
        shutil.copy(cwd / "release.zip", isolated)
        (isolated / "read_receipt.py").write_text(blocks(page, "python")[0])
        require(shlex.split(run) == ["PYTHONPATH=release.zip", "python3", "read_receipt.py"],
                "Incorrect ZIP invocation")
        execute([os.getenv("TARSPYTHON_BIN") or "python3", "read_receipt.py"], isolated,
                dict(env, PYTHONPATH="release.zip"), "73 42 9900 CNY")
        return

    package = cwd / "sdk/py"
    paths = {p.relative_to(package).as_posix() for p in package.rglob("*.py")}
    with zipfile.ZipFile(cwd / "release.zip") as archive:
        require(len(paths) == 15 and set(archive.namelist()) == paths, "Incomplete ZIP")

    def written(expected):
        files = json.loads((cwd / "python.json").read_text())["files"]
        targets = (cwd / "python.d").read_text().split(":", 1)[0].replace("\\", "").split()
        require(set(files) == set(targets) == {"sdk/py/" + p for p in expected}, "Incorrect Python write set")

    written(paths)
    code = {p for p in paths if not p.endswith("__init__.py")}
    custom = package / "Payments/__init__.py"
    custom.write_text("VERSION = 7\n")
    regenerate, = [line for line in consume.splitlines() if "--manifest_out=" in line]
    execute(bash(regenerate), cwd, env)
    written(code)
    missing = "Orders/__init__.py"
    (package / missing).unlink()
    execute(bash(regenerate), cwd, env)
    written(code | {missing})
    require((package / missing).is_file() and custom.read_text() == "VERSION = 7\n", "Invalid package repair")


def commerce_language(lang, cwd):
    """Use only the toolchain for this language, even on a single-SDK worker."""
    publish, _, _, _, other, js = blocks("commerce.md", "sh")
    cwd.mkdir()
    env = shell_env(cwd)
    shutil.copytree(GUIDE / "idl/commerce", cwd / "idl/commerce")
    execute(bash(publish), cwd, env)
    shutil.rmtree(cwd / "idl")
    selected = [line for line in (other + js).splitlines() if f"--{lang}_out=" in line]
    require(selected, f"Missing commerce command for {lang}")
    execute(bash("\n".join(selected)), cwd, env)
    sdk = cwd / "sdk"
    if lang in ("java", "android"):
        cp = java_cp() if lang == "java" else os.getenv("TARS_ANDROID_CP", os.pathsep.join(
            str(ROOT / f"java/{name}/build/libs/{name}-2.0.0.jar") for name in ("tars-android", "tars-codec")))
        execute([javac_path(), "-proc:none", "-cp", cp, "-d", "classes", *(sdk / lang).rglob("*.java")], cwd)
    elif lang == "kotlin":
        execute([os.getenv("KOTLINC", "kotlinc"), "-cp", java_cp(), "-d", "classes",
                 *sdk.glob("kotlin/*/*.kt")], cwd)
    elif lang == "rust":
        (cwd / "tars").symlink_to(Path(os.getenv("TARSRUST_DIR", ROOT / "rust")).resolve())
        (cwd / "Cargo.toml").write_text((DEMO / "Cargo.toml.in").read_text().replace("@RUST@", "tars"))
        (cwd / "src").mkdir()
        modules = []
        for path in sorted(sdk.glob("rust/*.rs")):
            name, = re.findall(r"^// tarsc rust module: (\S+)$", path.read_text(), re.M)
            modules.append(f'#[path = "../sdk/rust/{path.name}"] pub mod {name};')
        require(len(modules) == 9, "Expected nine Rust modules")
        (cwd / "HTTP2Client.tars").write_text("module Http {struct Row {0 require int id;};};")
        (cwd / "XMLParser.tars").write_text('#include "HTTP2Client.tars"\nmodule Xml {struct Page {0 require Http::Row row;};};')
        execute(["tarsc", "--rust_out=src/generated", "HTTP2Client.tars", "XMLParser.tars"], cwd, env)
        example, = blocks("naming.md", "rust")
        for path in cwd.glob("src/generated/*.rs"):
            name, = re.findall(r"^// tarsc rust module: (\S+)$", path.read_text(), re.M)
            require(f"pub mod {name};" in example, "Wrong Rust module spelling")
        (cwd / "src/lib.rs").write_text(example + "\n".join(modules))
        execute(["cargo", "check", "--quiet"], cwd)
    elif lang == "c":
        header_pair(cwd, env, "c")
        execute([os.getenv("CC", "cc"), "-std=c99", "-I" + str(ROOT / "tup/tup-c"), "-Isdk/c",
                 "-fsyntax-only", *sdk.glob("c/*.c")], cwd)
    elif lang == "objc":
        execute(["clang", "-fobjc-arc", "-fsyntax-only", *sdk.glob("objc/*.m")], cwd)
    elif lang == "swift":
        execute(["swiftc", "-typecheck", *sdk.glob("swift/*/*.swift")], cwd)
    elif lang == "csharp":
        compiler = ["mono", os.environ["CSC_EXE"]] if os.getenv("CSC_EXE") else ["csc"]
        execute([*compiler, "-nologo", "-target:library", "-out:commerce.dll", *sdk.glob("cs/*/*.cs")], cwd)
    elif lang == "php":
        execute([os.getenv("TARSPHP_BIN") or "php", "-r", r"""
foreach (glob('sdk/php/*/*.php') as $file) require_once $file;
$r = new \Payments\Receipt();
if (!($r->purchase->buyer instanceof \Accounts\Buyer) || !($r->paid instanceof \Finance\Money)) exit(1);
"""], cwd)
    elif lang in ("node", "typescript"):
        (cwd / "node_modules").symlink_to(Path(os.environ["NODE_TEST_ROOT"]).resolve() / "node_modules")
        directory = "node" if lang == "node" else "ts"
        if lang == "typescript":
            execute(["node", "node_modules/typescript/bin/tsc", "--strict", "--skipLibCheck",
                     "--target", "ES2020", "--module", "commonjs", "--types", "node", *sdk.glob("ts/*.ts")], cwd)
        go, = [line for line in blocks("commerce.md", "sh")[1].splitlines() if "--go_out=" in line]
        execute(bash(go), cwd, env)
        go_env(cwd)
        exchange(cwd, directory)
    else:
        raise ValueError(lang)


def exchange(cwd, directory, *, python=False):
    values = [2**53-1, 2**53+1, -(2**53+1), 2**63-1, -(2**63)]
    (cwd / "values.json").write_text(json.dumps(list(map(str, values))))
    shutil.copy(SUITE / "fixtures/commerce.cjs", cwd)
    execute(["node", "commerce.cjs", directory, "write"], cwd)
    if python:
        shutil.copy(SUITE / "fixtures/commerce.py", cwd)
        execute([os.getenv("TARSPYTHON_BIN") or "python3", "commerce.py"], cwd,
                dict(os.environ, PYTHONPATH="release.zip"))
    else:
        shutil.copy(SUITE / "fixtures/commerce.go.in", cwd / "receipt.go")
        execute(["go", "run", "-mod=mod", "receipt.go"], cwd, dict(os.environ, GOWORK="off"))
    execute(["node", "commerce.cjs", directory, "read"], cwd)


def header_pair(cwd, env, lang):
    # Separate roots let both spellings exist on a case-insensitive volume.
    names = ("Ship-Order", "Ship_Order") if lang == "c" else ("URLTypes", "UrlTypes")
    for pair in (names, ("Types", "Types")):
        root = cwd / pair[0]
        root.mkdir()
        compile_headers(root, env, lang, pair)


def compile_headers(cwd, env, lang, names):
    headers = []
    for name, team in zip(names, ("First", "Second")):
        folder = cwd / team
        folder.mkdir()
        (folder / (name + ".tars")).write_text(f"module {team} {{ struct Row {{ 0 require int id; }}; }};")
        execute(["tarsc", f"--{lang}_out=.", name + ".tars"], folder, env)
        headers.append(f'#include "{team}/{name}.h"\n')
    if lang == "c":
        compiler = [os.getenv("CC", "cc"), "-std=c99", "-I" + str(ROOT / "tup/tup-c")]
        declarations = "First_Row *a; Second_Row *b;"
    else:
        compiler = [os.getenv("CXX", "c++"), "-std=c++17", *cpp_includes()]
        declarations = "First::Row a; Second::Row b;"
    for order in (headers, headers[::-1]):
        path = cwd / ("both." + lang)
        path.write_text("".join(order) + declarations)
        execute([*compiler, "-fsyntax-only", path], cwd)
