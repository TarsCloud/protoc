"""Cross-check the public entry points outside the compiler handbook."""
import re
import shlex
import shutil
from urllib.parse import unquote

from checks import report
from checks.core import DOCS, GUIDE, compiler_path, execute, require


def check_links(page):
    text = page.read_text()
    # Only local Markdown destinations. Ignore examples in fenced blocks.
    text = re.sub(r"^```.*?^```[ \t]*$", "", text, flags=re.M | re.S)
    targets = re.findall(r"\]\(([^\s)#]+)", text)
    for raw in targets:
        if raw.startswith("/") or re.match(r"^[a-zA-Z]+:", raw):
            continue
        path = page.parent / unquote(raw.split("?")[0])
        require(path.exists(), f"{page}: missing local file {raw}")


def check_rust(page):
    text = page.read_text()
    for line in text.splitlines():
        if page.parent.name == "tarsrust" or page.stem == "tarsrust" or "rust" in line.lower():
            require(not re.search(r"实验性|实验阶段|实验版本|仅供实验|试验性|请勿用于生产环境|experimental", line, re.I),
                    f"{page}: stale Rust status")
    if page.name in ("tarsc.md", "install.md", "faq.md") and page.parent.name == "tarsrust":
        require("install-tarsc.sh --resolve" in text and "回退到通过 Go" not in text,
                f"{page}: incorrect Rust resolver")


def catalog(cwd):
    report.step("developer entry points and Rust guides")
    pages = [DOCS / name for name in ("README.md", "SUMMARY.md", "question/daily_question.md")]
    for folder in ("base", "dev", "hello-world", "demo", "env", "installation", "k8s"):
        pages.extend(p for p in (DOCS / folder).rglob("*.md")
                     if "backup" not in p.parts and GUIDE not in p.parents)
    for page in pages:
        check_links(page)
        check_rust(page)
    check_rust(GUIDE / "rust.md")
    for page in ("README.md", "SUMMARY.md", "env/README.md", "base/README.md",
                 "base/tars-intro.md", "base/tars-concept.md", "base/tars-tup.md"):
        require("dev/tarsc" in (DOCS / page).read_text(), f"{page}: missing compiler guide")
    for lang in ("go", "cpp", "python", "nodejs", "typescript", "php", "java", "kotlin", "rust", "others",
                 "android", "c", "csharp", "swift", "objc"):
        text = (GUIDE / (lang + ".md")).read_text()
        for target in ("multi-file", "naming", "multi-team"):
            require(f"]({target}.md)" in text, f"{lang}: missing {target} guide")
    start = (GUIDE / "getting-started.md").read_text()
    sdk_pin, = re.findall(r"git -C TarsGo checkout --detach (\S+)", start)
    require(f"git -C go checkout --detach {sdk_pin}\n" in start, "Mismatched TarsGo revisions")
    revision, = re.findall(r"git -C protoc checkout --detach ([a-f0-9]{40})", start)
    for name in ("install.md", "versions.md", "../tarsc.md"):
        require(revision in (GUIDE / name).read_text(), f"{name}: mismatched compiler revision")
    summary = (DOCS / "SUMMARY.md").read_text()
    for folder in ("tarsandroid", "tarscsharp", "tarsios", "tarsc-runtime"):
        for page in (DOCS / "dev" / folder).glob("*.md"):
            require(str(page.relative_to(DOCS)) in summary, f"Missing navigation for {page}")
    for page in ("tarscpp/windows", "tarsios/swift", "tarsios/objc", "tarsandroid/quickstart",
                 "tarscsharp/quickstart", "tarsc-runtime/c"):
        require(f"(dev/{page}.md)" in summary and (DOCS / ("dev/" + page + ".md")).is_file(),
                f"Incompatible TarsDocs checkout: missing {page}, select matching TARS_DOCS_DIR")
    report.step("shared Hello IDL and SDK migration commands")
    cwd.mkdir()
    shutil.copy(GUIDE / "Hello.tars", cwd)
    binary = compiler_path()
    concept = (DOCS / "base/tars-concept.md").read_text()
    commands = re.findall(r"`tarsc (--cpp_out=[^`]+)`", concept)
    require(len(commands) == 1, "Missing combined C++/Go example")
    execute([binary, *shlex.split(commands[0])], cwd)
    for path in ("gen/cpp/Hello.h", "gen/go/testapp/Hello.go"):
        require(path in concept and (cwd / path).is_file(), f"Incorrect Hello output: {path}")
    node = (DOCS / "dev/tars.js/tars2node.md").read_text()
    lines = re.findall(r'^"\$TARSC_EXECUTABLE" (--compat=tars2node .*)$', node, re.M)
    require(len(lines) == 2, "Missing Node client or TS server command")
    for line in lines:
        execute([binary, *shlex.split(line)], cwd)
    for path in ("HelloProxy.js", "HelloProxy.d.ts", "src/Hello.ts", "src/HelloImp.ts"):
        require((cwd / path).is_file(), "Missing " + path)
    require("TestApp.HelloProxy" in node and "TestApp.HelloProxy" in (cwd / "HelloProxy.js").read_text(),
            "Incorrect Node proxy name")
    require("直接 long 字段" in node and "Stream.List<number>" in node, "Missing long_type limits")
    shutil.copy(GUIDE / "UserService.tars", cwd)
    execute([binary, "--typescript_out=runtime=tars,client=true,long_type=string:types", "UserService.tars"], cwd)
    sources = "\n".join(p.read_text() for p in (cwd / "types").rglob("*.ts"))
    for pattern in (r"id\s*:\s*string", r"getUser\(id: number", r"getUsers\(ids: Stream.List<number>"):
        require(re.search(pattern, sources), "Unexpected TypeScript long mapping " + pattern)
    protocol = (DOCS / "base/tars-protocol.md").read_text()
    for field, error in (("byte payload[16]", None), ("vector<byte> payload", None),
                         ("byte *payload", "expected field name")):
        declaration = "0 require " + field + ";"
        require(declaration in protocol, f"Missing IDL example: {field}")
        (cwd / "Probe.tars").write_text("module Probe { struct Data { " + declaration + " }; };")
        output = cwd / "probe/Probe.h"
        output.unlink(missing_ok=True)
        execute([binary, "--cpp_out=probe", "Probe.tars"], cwd, error=error)
        if not error:
            header = output.read_text()
            require("vector<tars::Char> payload;" in header and "payloadLen" not in header,
                    "Unexpected byte vector layout")

    # The grammar guide presents declarations separately before a complete module.
    declarations = re.findall(r"^```\n((?:enum TE|const int a|struct Test|interface Demo|module MemCache)\b.*?)^```",
                              protocol, re.M | re.S)
    require(len(declarations) == 5, "Missing protocol declarations")
    combined = "module Guide {\n" + "\n".join(declarations[:-1]) + "\n};\n" + declarations[-1]
    (cwd / "Guide.tars").write_text(combined)
    execute([binary, "--cpp_out=protocol", "Guide.tars"], cwd)
    generated = (cwd / "protocol/Guide.h").read_text()
    for symbol in ("etos(", "stoe(", "operator<", "DemoPrx", "MemCacheIPrx"):
        require(symbol in generated, f"Missing C++ API: {symbol}")
