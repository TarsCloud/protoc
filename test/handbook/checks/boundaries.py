import json
import re
import shlex
import shutil
import zipfile

from checks import report
from checks.core import GUIDE, baseline, compiler_path, execute, require


def boundaries(cwd):
    binary = compiler_path()
    source = cwd / "Edge.tars"

    def run(body, *flags, error=None):
        source.write_text("module Edge { " + body + " };\n")
        execute([binary, *flags, "Edge.tars"], cwd, error=error)
        return (cwd / "command.log").read_text()

    old = baseline() != "current"
    for direction in ("in", "out", "mixed"):
        params = [("out " if direction == "out" or direction == "mixed" and i % 2 else "") +
                  f"int p{i}" for i in range(256)]
        for size in (255, 256):
            body = "interface I { int f(" + ",".join(params[:size]) + "); };"
            run(body, "--go_out=limits", error="maximum is 255" if size == 256 and not old else None)
    if report.current_case("enum int32 and floating-point ranges"):
        for body, message in [
            ("enum State { LAST = 2147483647, NEXT };", "out of range for int32"),
            ("enum State { TOO_LOW = -2147483649 };", "out of range for int32"),
            ("struct T {0 optional float n = 3.5e38;};", "floating-point float"),
            ("const double A = 1e-50; struct T {0 require float n = A;};", "underflows to zero"),
            ("const double D = 1e-400;", "underflows to zero"),
        ]:
            run(body, "--fatal_warnings", "--go_out=invalid", error=message)
            require(not list((cwd / "invalid").rglob("*.go")), "Emitted invalid numeric model")
    if report.current_case("constant resolution, wire order and JVM slots"):
        (cwd / "Base.tars").write_text("module Base { const long ROOT_ID = 0x2A; const long REF = ROOT_ID; };")
        (cwd / "Other.tars").write_text('#include "Base.tars"\nmodule Other {struct Sample {'
                                       '0 require long id = Base::REF; };};')
        execute([binary, "--java_out=j", "--kotlin_out=k", "--csharp_out=cs",
                 "--node_out=runtime=tars,long_type=string:js", "Other.tars"], cwd)
        for path, marker in (("j/other/Sample.java", "id = 0x2AL"), ("k/other/Sample.kt", "Long = 0x2AL"),
                             ("cs/Other/Other.cs", "= 0x2A;"), ("js/OtherTars.js", '()=>"42"')):
            require(marker in (cwd / path).read_text(), f"Unresolved cross-module constant in {path}")
        # A forward-only decoder cannot recover a lower tag after a higher one.
        models = {
            "android": "prx/Edge/Item.java", "java": "edge/Item.java", "kotlin": "edge/Item.kt",
            "c": "Edge.c", "csharp": "Edge/Edge.cs", "node": "Edge/Edge.js",
            "typescript": "edge/types.ts", "objc": "EdgeEdge.m", "swift": "Edge/EdgeTypes.swift",
            "php": "Edge/Edge.php",
        }
        run("struct Item { 2 require int later; 1 optional string earlier; };",
            *(f"--{lang}_out=wire/{lang}" for lang in models))
        for lang, path in models.items():
            code = (cwd / "wire" / lang / path).read_text().lower()
            if lang == "php":
                require(code.index("1 => array(") < code.index("2 => array("), "PHP schema order")
                continue
            for method in ("write", "read"):
                names = [name for line in code.splitlines() if method in line
                         for name in re.findall(r"\b(earlier|later)\b", line)[:1]]
                require(names == ["earlier", "later"], f"{lang} {method} tag order: {names}")
        # Exercise generated context/callback overloads and Kotlin default masks.
        for target, typ, limit in (
            ("java", "long", 126), ("java", "int", 252), ("java", "out double", 126),
            ("java", "unsigned int", 126), ("java", "double", 127),
            ("android", "long", 126), ("kotlin", "long", 123),
            ("kotlin", "int", 243), ("kotlin", "out long", 126),
        ):
            options = "client=true:" if target == "android" else ""
            if typ == "double":
                options = "mode=servant:"
            for count in (limit, limit + 1):
                params = ",".join(f"{typ} p{i}" for i in range(count))
                run(f"interface I {{ int many({params}); }};", f"--{target}_out={options}jvm",
                    error="JVM parameter slots" if count > limit else None)
        params = ",".join(f"long p{i}" for i in range(128))
        run(f"interface I {{ int many({params}); }};", "--android_out=models")
    tags = run("struct T {255 require int a;};", "--print_free_tags")
    require("free: 0-254" in tags and (old or "256-max" not in tags), tags)
    run("struct T {256 require int a;};", "--fatal_warnings", "--go_out=go",
        error=None if old else "tag 256 outside Tars range 0-255")
    if old:
        code = (cwd / "go/edge/Edge.go").read_text()
        require("WriteInt32(st.A, 256)" in code, "Recheck legacy tag behavior")
    run("struct T {0 require byte payload[16];};", "--cpp_out=cpp")
    header = (cwd / "cpp/Edge.h").read_text()
    require("vector<tars::Char> payload;" in header and "payloadLen" not in header, "Array layout changed")
    run("struct T {0 require byte *payload;};", "--cpp_out=cpp", error="expected field name")
    model = "struct T {0 require int id;}; "
    run("struct T {0 require Nope data;};", "--go_out=go", error="undefined type")
    run("struct T {0 require int a; 1 optional int a;};", "--go_out=go", error="duplicate field name")
    run(model + model, "--go_out=go", error="duplicate symbol")
    (cwd / "A.tars").write_text('#include "B.tars"\nmodule A {struct T {0 require int a;};};')
    (cwd / "B.tars").write_text('#include "A.tars"\nmodule B {struct T {0 require int a;};};')
    execute([binary, "--cpp_out=cpp", "A.tars"], cwd, error="circular #include detected")
    run(model + "key[T, missing];", "--cpp_out=cpp", error="undefined field")
    for body, diagnostic in ((model + "key[T,id,id];", "duplicate field"),
                             ("interface I {int f(routekey long a, routekey long b);};",
                              "multiple routekey")):
        require(diagnostic in run(body, "--cpp_out=cpp"), diagnostic)
        run(body, "--fatal_warnings", "--cpp_out=cpp", error=diagnostic)

    shutil.copy(GUIDE / "Hello.tars", cwd)
    for lang, ext in (("node", "js"), ("typescript", "ts")):
        cmd = [binary, f"--{lang}_out=runtime=tars,server=true:{lang}", "Hello.tars"]
        execute(cmd, cwd)
        impl = cwd / lang / ("HelloImp." + ext)
        require(impl.is_file(), f"Missing {impl}")
        impl.write_text("// handwritten\n")
        execute(cmd, cwd)
        require(impl.read_text() == "// handwritten\n", f"Overwrote {impl}")

    for ext in ("jar", "zip"):
        dest = cwd / ("src." + ext)
        execute([binary, "--java_out=" + str(dest), "--manifest_out=files.json", "Hello.tars"], cwd)
        with zipfile.ZipFile(dest) as jar:
            expected = {"testapp/" + name + ".java" for name in
                        ("User", "HelloPrx", "HelloPrxCallback", "HelloPrxProxy",
                         "HelloServant", "HelloServantDispatcher")}
            require(set(jar.namelist()) == expected and jar.testzip() is None, str(jar.namelist()))
        require(json.loads((cwd / "files.json").read_text())["files"] == [str(dest)], "Archive manifest")
    fields(cwd)


def fields(cwd):
    # Read the actual column types from both Markdown tables for statically typed targets.
    tables = (GUIDE / "types.md").read_text().split("## 标量、无符号整数与字节流")[1].split("**使用时")[0]
    rows = {}
    for line in tables.splitlines():
        if not line.startswith("| "):
            continue
        label, *cells = [c.strip().strip("`") for c in line.strip("|").split("|")]
        for lang in label.replace(" 模型", "").split("、"):
            rows.setdefault(lang, []).extend(t.strip() for c in cells for t in c.split(" / "))
    labels = ("C++", "Go", "Java", "Kotlin", "Node.js", "TypeScript", "Python", "PHP",
              "Rust", "Android", "C", "C#", "Swift", "Objective-C")
    names = "enabled b s n big ratio cost title data ub us ui".split()
    commands = re.findall(r"^\| \[.*?\]\(.*?\) \| `(tarsc [^`]+)`", (GUIDE / "README.md").read_text(), re.M)
    require(len(commands) == len(labels), "Expected 14 Fields commands")
    for label, command in zip(labels, commands):
        dest = cwd / ("fields-" + label)
        dest.mkdir()
        shutil.copy(GUIDE / "Fields.tars", dest)
        execute([compiler_path(), *shlex.split(command.replace("Hello.tars", "Fields.tars"))[1:]], dest)
        code = "\n".join(p.read_text() for p in dest.rglob("*") if p.is_file() and p.suffix not in (".log", ".tars"))
        if label in ("Node.js", "TypeScript", "Python", "PHP"):
            expected = {
                "Node.js": ["boolean", "number，直接 long 字段可选 string", "number", "string", "Stream.BinBuffer", "number"],
                "Python": ["bool", "int，按字段宽度编码", "float", "str", "bytes", "int，编解码器使用对应无符号类型"],
                "PHP": ["bool", "int，long 需 64 位环境", "float", "string", "TARS_Vector，元素类型 CHAR", "int，编解码器使用对应无符号类型"],
            }
            require(rows[label] == expected["Node.js" if label == "TypeScript" else label],
                    f"{label} runtime mapping differs: {rows[label]}")
            wire = "Boolean Int8 Int16 Int32 Int64 Float Double String Bytes UInt8 UInt16 UInt32".split()
            if label == "Python":
                actual = re.findall(r'\("(\w+)", tarscore\.(\w+),', code)
                wire = [t.lower() for t in wire]
            elif label == "PHP":
                actual = re.findall(r"'name'=>'(\w+)'.*?TARS::(\w+)", code)
                wire = "BOOL CHAR SHORT INT32 INT64 FLOAT DOUBLE STRING VECTOR UINT8 UINT16 UINT32".split()
                require("TARS_Vector(\\TARS::CHAR)" in code, "Incorrect PHP bytes")
            else:
                actual = re.findall(r'name:"(\w+)",tag:\d+,.*?kind:"(\w+)"', code)
            require(actual == list(zip(names, wire)), f"{label} wire fields: {actual}")
            continue
        require(len(rows[label]) == len(names), f"{label} table: {rows[label]}")
        for key, value in zip(names, rows[label]):
            if label in ("Go", "C#"):
                key = key.capitalize()
            typ = re.escape(value).replace(r"\*", r"\s*\*")
            if label == "Go":
                pattern = rf"\b{key}\s+{typ}\s"
            elif label in ("Kotlin", "Swift", "Rust"):
                pattern = rf"\b{key}:\s*{typ}(?=[ ,\n])"
            else:
                pattern = rf"\b{typ}\s*\b{key}\b"
            require(re.search(pattern, code), f"{label} {key} differs from {value}")
