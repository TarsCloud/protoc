import os
import re
import shlex
import shutil
from pathlib import Path

from checks import report
from checks.modules import modules
from checks.commerce import commerce_language
from checks.module_probes import enum_constants
from checks.literals import literals
from checks.commands import blocks, client_command, generate_page, handbook_commands, snippet
from checks.core import (
    DEMO,
    DOCS,
    GUIDE,
    LOCAL,
    ROOT,
    SUITE,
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
from checks.transport import broken_frames, exact_ids, failures, rejected_call, unsafe_ids


def standalone_go(cwd):
    project = cwd / "hello-project"
    project.mkdir()
    for src in (GUIDE / "Hello.tars", GUIDE / "UserService.tars", DEMO / "server.conf"):
        shutil.copy(src, project)
    for name in ("server", "client"):
        dest = project / "cmd" / name
        dest.mkdir(parents=True)
        shutil.copy(DEMO / (name + ".go"), dest / "main.go")
    sdk = str(Path(os.getenv("TARSGO_DIR", ROOT / "go")).resolve())
    env = dict(os.environ, GOWORK="off")
    for block in blocks("getting-started.md", "sh")[1:3]:
        for line in block.splitlines():
            if line.startswith(("go mod ", "go build ", "tarsc ")):
                args = [a.replace("$TARSGO_DIR", sdk) for a in shlex.split(line)]
                if args[0] == "tarsc":
                    args[0] = compiler_path()
                execute(args, project, env)
    start = blocks("getting-started.md", "sh")[2].strip().splitlines()[-1]
    with service("server", project, shlex.split(start)):
        client, = re.findall(r"在另一个终端进入同一目录执行 `([^`]+)`", (GUIDE / "getting-started.md").read_text())
        execute(shlex.split(client), project, dict(env, TARS_EXPECT_LANG="go"), "Hello, Tars 42")
    failures(project, env, shlex.split(start))


def dynamic_js(cwd, lang):
    (cwd / "node_modules").symlink_to(Path(os.environ["NODE_TEST_ROOT"]).resolve() / "node_modules")
    if report.current_case("wire interoperability"):
        work = cwd / "wire"
        work.mkdir()
        shutil.copy(SUITE / "fixtures/wire.cjs", work)
        shutil.copy(SUITE / "fixtures/wire.go.in", work / "wire.go")
        execute([compiler_path(), "--go_out=gen/go", f"--{lang}_out=runtime=tars,long_type=string:models",
                 SUITE / "fixtures/Wire.tars"], work)
        if lang == "typescript":
            execute(["node", "../node_modules/typescript/bin/tsc", "--strict", "--skipLibCheck",
                     "--target", "ES2020", "--module", "commonjs", "--types", "node",
                     "models/WireTars.ts"], work)
        execute(["node", "wire.cjs", "write"], work)
        execute(["go", "run", "-mod=mod", "wire.go"], work, go_env(work))
        execute(["node", "wire.cjs", "read"], work)
    report.step("JS model defaults")
    flags = SUITE / "fixtures/Flags.tars"
    legacy = ["--ts"] if lang == "typescript" else []
    execute([compiler_path(), "--compat=tars2node", *legacy, "--client", "--dir=legacy", flags], cwd)
    execute([compiler_path(), f"--{lang}_out=runtime=tars:models", flags,
             GUIDE / "Fields.tars", GUIDE / "UserService.tars"], cwd)
    if lang == "typescript":
        execute(["node", "node_modules/typescript/bin/tsc", "--strict", "--skipLibCheck",
                 "--target", "ES2020", "--module", "commonjs", "--types", "node",
                 "models/FieldsTars.ts", "models/UserServiceTars.ts",
                 "models/FlagsTars.ts", "legacy/FlagsProxy.ts"], cwd)
    execute(["node", "-e", """
const assert = require("node:assert/strict");
const native = new (require("./models/FlagsTars").Sample.Flags)();
const legacy = new (require("./legacy/FlagsProxy").Sample.Flags)();
assert.equal(native.enabled, false);
assert.equal(legacy.enabled, false);
assert.equal(native.extra, false);
assert.equal(legacy.extra, true);
const f = new (require("./models/FieldsTars").Sample.Fields)();
assert.equal(f.enabled, true);
assert.equal(f.big, 0);
assert.ok(f.data instanceof require("@tars/stream").BinBuffer);
const u = new (require("./models/UserServiceTars").Demo.UserInfo)();
u.tags.push("dev");
u.attrs.set("role", "dev");
assert.equal(u.tags.at(0), "dev");
assert.equal(u.attrs.get("role"), "dev");
"""], cwd)


def runtime(lang, cwd):
    def run(target, expected, env=None):
        cmd = client_command(target) if target != "go-hello" else ["bash", DEMO / "run.sh", target]
        execute(cmd, cwd, env, expected)

    if report.current_case("defaults" + (" and Go container exchange" if lang == "csharp" else "")):
        literals(lang, cwd / "literals")
    if lang in ("cpp", "go", "csharp", "swift", "node", "typescript", "python") and report.current_case("external enum constants"):
        enum_constants(lang, cwd / "constants")
    if lang in ("rust", "python", "go", "php", "swift", "objc", "csharp", "c") and report.current_case("multi-module examples"):
        modules(lang, cwd / "modules")
    if lang not in ("cpp", "go", "python") and report.current_case("commerce SDK"):
        commerce_language(lang, cwd / "commerce")
    report.step("language examples")
    if lang in LOCAL:
        run(lang, "1 Tars")
        if lang == "swift":
            execute([compiler_path(), "--swift_out=models_only:gen/swift", GUIDE / "UserService.tars"], cwd)
            (cwd / "main.swift").write_text(snippet("others.md", "swift-status"))
            swift = next(b for b in blocks("others.md", "sh") if b.startswith("swiftc "))
            execute(bash(swift), cwd, expected="dataCorrupted status")
            output = "true 0\ntrue 0\nfalse 0\ndataCorrupted status\n"
            require(output in blocks("others.md", "text") and (cwd / "command.log").read_text().endswith(output),
                    "Swift absent/null/zero/unknown enum mismatch")
        elif lang == "csharp":
            execute([compiler_path(), "--csharp_out=gen/cs", GUIDE / "UserService.tars"], cwd)
            (cwd / "Out.cs").write_text("""
using System.Collections.Generic;
using Demo;
class Service : UserServiceServant {
    public override int getUser(long id, out UserInfo user) {
        user = new UserInfo { Id = id, Name = "Tars" };
        return 0;
    }
    public override int getUsers(List<long> ids, out List<UserInfo> users) {
        users = ids.ConvertAll(id => new UserInfo { Id = id, Name = "Tars" });
        return 0;
    }
    public override int updateUser(UserInfo user) { return user.Name == "" ? -1 : 0; }
    static void Main() {
        var proxy = new UserServicePrx();
        proxy.SetInvokeFunc(new Service().Dispatch);
""" + snippet("others.md", "cs-out") + """
        List<UserInfo> batch;
        if (proxy.getUsers(new List<long>{43,42,43}, out batch) != 0 || batch.Count != 3 ||
            batch[0].Id != 43 || batch[1].Id != 42 || batch[2].Id != 43 ||
            proxy.getUsers(new List<long>(), out batch) != 0 || batch.Count != 0 ||
            proxy.updateUser(user) != 0 || proxy.updateUser(new UserInfo()) != -1)
            throw new System.Exception("C# batch or update failed");
        proxy.SetInvokeAsyncFunc((name, data) =>
            System.Threading.Tasks.Task.FromException<byte[]>(new System.TimeoutException("transport")));
        try {
            System.Threading.Tasks.Task<int> task = proxy.getUserAsync(42L);
            task.GetAwaiter().GetResult();
            throw new System.Exception("Expected transport failure");
        } catch (System.TimeoutException ex) when (ex.Message == "transport") {
            System.Console.WriteLine("async failure propagated");
        }
    }
}
""")
            compiler = ["mono", os.environ["CSC_EXE"]] if os.getenv("CSC_EXE") else ["csc"]
            execute([*compiler, "-nologo", "-out:out.exe", *cwd.glob("gen/cs/Demo/*.cs"), "Out.cs"], cwd)
            execute(["mono", "out.exe"], cwd, expected="Tars")
            require("async failure propagated" in (cwd / "command.log").read_text().splitlines(),
                    "Missing async transport exception")
        return
    env = os.environ.copy()
    if lang == "go":
        standalone_go(cwd)
    elif lang in ("cpp", "java", "kotlin", "android"):
        compile_examples(lang, cwd)
    if lang in ("node", "typescript"):
        dynamic_js(cwd, lang)
    report.step("RPC examples")
    if lang == "rust":
        # Reproduce paths that previously broke the sed replacement.
        alias = cwd / "R&D | SDK"
        alias.symlink_to(Path(env.get("TARSRUST_DIR", ROOT / "rust")).resolve(), target_is_directory=True)
        env["TARSRUST_DIR"] = str(alias)
    if lang == "go":
        start, client = handbook_commands()
        (cwd / "docs").symlink_to(DOCS, target_is_directory=True)
        with service("server", cwd, start):
            execute(client, cwd, dict(env, TARS_EXPECT_LANG="go"), "Hello, Tars 42")
        gen = cwd / "generate"
        gen.mkdir()
        shutil.copy(GUIDE / "Hello.tars", gen)
        directive = next(b for b in blocks("go.md", "go") if b.startswith("//go:generate"))
        (gen / "generate.go").write_text("package hello\n" + directive)
        gen_env = shell_env(gen)
        execute(["go", "mod", "init", "example.com/hello"], gen, gen_env)
        execute(["go", "generate", "."], gen, gen_env)
        require((gen / "gen/go/testapp/Hello.go").is_file(), "Missing go generate output")
    else:
        with service("server", cwd):
            run(lang, "Hello, Tars 42", env)
            if lang == "php":
                php_example(cwd)
    if lang in ("rust", "cpp", "java", "kotlin"):
        rejected_call(lang, cwd, env)
    if lang in ("rust", "java", "cpp", "kotlin", "node", "typescript", "python"):
        with service(lang + "-server", cwd):
            report.step("Go client against " + lang)
            if lang == "node":
                literal, = re.findall(r"`(TARS_EXPECT_LANG=[^`]+)`", (DEMO / "README.md").read_text())
                setting, *command = shlex.split(literal)
                require(command == ["bash", "demo/run.sh", "go"] and setting == "TARS_EXPECT_LANG=node",
                        "Incorrect language probe")
                execute(["env", setting, "bash", GUIDE / command[1], command[2]], cwd, expected="Hello, Tars 42")
            else:
                run("go", "Hello, Tars 42", dict(os.environ, TARS_EXPECT_LANG=lang))
            if lang in ("node", "typescript"):
                unsafe_ids(cwd)
        if lang in ("node", "typescript"):
            exact_ids(cwd, lang)
    elif lang == "php":
        with service("php-server", cwd):
            broken_frames(cwd)
            run("go", "Hello, Tars 42", dict(os.environ, TARS_EXPECT_LANG=lang))
        with service(lang + "-hello", cwd):
            run("go-hello", "Hello, Tars")


def compile_examples(lang, cwd):
    # Wrap the method bodies shown in the guide in a minimal compilation unit.
    shutil.copy(GUIDE / "Hello.tars", cwd)
    mode = "client:" if lang == "android" else ""
    execute([compiler_path(), f"--{lang}_out={mode}gen", "Hello.tars"], cwd)
    if lang == "cpp":
        code = snippet("cpp.md", "cpp-server") + '\n#include "servant/Communicator.h"\n'
        code += 'void call(tars::Communicator& comm) {\n' + snippet("cpp.md", "cpp-client") + '}\n'
        (cwd / "example.cpp").write_text(code)
        execute([os.getenv("CXX", "c++"), "-std=c++17", "-fsyntax-only", "-Igen",
                 *cpp_includes(), "example.cpp"], cwd)
        return
    # Compile an accepted large method, including all generated asynchronous overloads.
    count = 123 if lang == "kotlin" else 126
    params = ",".join(f"long p{i}" for i in range(count))
    java = Path(javac_path()).with_name("java")
    structs = ""
    if lang in ("java", "kotlin") and report.current_case("wide JVM constructors"):
        for name, size in (("Fits", 124 if lang == "kotlin" else 127), ("Large", 128)):
            fields = "".join(f"{i} require long p{i};" for i in range(size))
            structs += f"struct {name} {{ {fields} }};"
        if lang == "kotlin":
            shutil.copy(SUITE / "fixtures/Probe.kt", cwd)
    (cwd / "Wide.tars").write_text(f"module Wide {{ {structs} interface WideService {{ int many({params}); }}; }};")
    execute([compiler_path(), f"--{lang}_out={mode}gen", "Wide.tars"], cwd)
    if lang == "kotlin":
        for name in ("kt-server", "kt-client"):
            (cwd / (name + ".kt")).write_text(snippet("kotlin.md", name))
        execute([os.getenv("KOTLINC", "kotlinc"), "-cp", java_cp(), "-d", "classes",
                 *cwd.glob("*.kt"), *cwd.glob("gen/*/*.kt")], cwd)
        if structs:
            execute([java, "-cp", "classes" + os.pathsep + java_cp(), "ProbeKt"], cwd)
        return
    if lang == "java":
        (cwd / "HelloImpl.java").write_text(snippet("java.md", "java-server"))
        method = "void call(com.qq.tars.client.Communicator communicator)"
        body = snippet("java.md", "java-client")
        cp = java_cp()
    else:
        method = "void call()"
        body = snippet("others.md", "android-client")
        cp = os.getenv("TARS_ANDROID_CP", os.pathsep.join(
            str(ROOT / f"java/{name}/build/libs/{name}-2.0.0.jar")
            for name in ("tars-android", "tars-codec")))
    (cwd / "Call.java").write_text("class Call { " + method + " throws Exception {\n" + body + "} }\n")
    proxy = "wide.WideServicePrx" if lang == "java" else "prx.Wide.WideServicePrx"
    check = """
        if (wide.Fits.class.getConstructors().length != 2) throw new AssertionError();
        wide.Large original = new wide.Large();
        original.setP0(Long.MIN_VALUE);
        original.setP127(Long.MAX_VALUE);
        com.qq.tars.protocol.tars.TarsOutputStream out = new com.qq.tars.protocol.tars.TarsOutputStream();
        original.writeTo(out);
        wide.Large copy = new wide.Large();
        copy.readFrom(new com.qq.tars.protocol.tars.TarsInputStream(out.toByteArray()));
        if (copy.getP0() != Long.MIN_VALUE || copy.getP127() != Long.MAX_VALUE) throw new AssertionError();
    """ if structs else ""
    (cwd / "Probe.java").write_text('class Probe { public static void main(String[] args) throws Exception {'
                                   f'Class.forName("{proxy}");' + check + '} }')
    execute([javac_path(), "-proc:none", "-cp", cp, "-d", "classes", *cwd.glob("*.java"), *(cwd / "gen").rglob("*.java")], cwd)
    execute([java, "-cp", "classes" + os.pathsep + cp, "Probe"], cwd)


def php_example(cwd):
    shutil.copy(GUIDE / "Hello.tars", cwd)
    generate_page("php.md", cwd)
    (cwd / "vendor").mkdir()
    loader = (DEMO / "client.php").read_text().split("require 'gen/php/")[0]
    (cwd / "vendor/autoload.php").write_text(loader)
    code = snippet("php.md", "php-client").removeprefix("<?php")
    code += "\n" + snippet("php.md", "php-server")
    env = dict(os.environ, TARSPHP_DIR=os.getenv("TARSPHP_DIR", str(ROOT / "php")))
    execute([os.getenv("TARSPHP_BIN", "php"), "-r", code], cwd, env, "Hello, Tars")
    execute([compiler_path(), "--php_out=gen/php", GUIDE / "Fields.tars"], cwd)
    execute([os.getenv("TARSPHP_BIN", "php"), "-r", r"""
require "gen/php/Sample/Fields.php";
$f = new \Sample\Fields();
if ($f->enabled !== null || !($f->data instanceof \TARS_Vector)) exit(1);
"""], cwd, env)
