"""Build the examples from the SDK pages in fresh projects."""
import os
import shutil
import sys

from checks import report
from checks.commands import blocks
from checks.mobile import swift_targets, dotnet_projects
from checks.core import (DEMO, GUIDE, ROOT, SUITE, bash, compiler_path, cpp_includes,
                         execute, require, service, shell_env, java_cp)


def sdk_guides(cwd):
    report.step("SDK locks and build entry points")
    execute([sys.executable, "-B", SUITE / "test_sdk_guides.py", "-v"], cwd, timeout=900)


def platforms(cwd):
    report.step("CMake and C99")
    env = shell_env(cwd)

    def project(name, page, *files):
        dest = cwd / name
        dest.mkdir()
        shutil.copy(GUIDE / "Hello.tars", dest)
        for file in files:
            shutil.copy(DEMO / file, dest)
        command, = blocks("../" + page + ".md", "sh")
        return dest, command

    dest, cmd = project("c", "tarsc-runtime/c", "check.c")
    cmake, = blocks("../tarsc-runtime/c.md", "cmake")
    (dest / "CMakeLists.txt").write_text(cmake)
    execute(bash(cmd), dest, env)
    require("100% tests passed" in (dest / "command.log").read_text(), "Missing CTest result")
    report.step("C AddressSanitizer")
    execute(bash("cmake -S . -B sanitized -DCMAKE_C_COMPILER=clang -DCMAKE_C_FLAGS=-fsanitize=address\n"
                 "cmake --build sanitized\n./sanitized/probe"), dest, env, "1 Tars")

    report.step("SwiftPM and TarsKit")
    dest, cmd = project("swift", "tarsios/swift")
    package, source = blocks("../tarsios/swift.md", "swift")
    (dest / "Package.swift").write_text(package)
    (dest / "main.swift").write_text(source)
    execute(bash(cmd), dest, env, "0001160454617273")
    execute([compiler_path(), "--swift_out=codec_only:bad", GUIDE / "UserService.tars"],
            dest, env, error="Swift codec_only supports")
    swift_targets(cwd, env)
    report.step("Objective-C ARC")
    dest, cmd = project("objc", "tarsios/objc", "main.m")
    execute(bash(cmd), dest, env, "1 Tars")

    report.step("Objective-C legacy ARC and manual ownership")
    legacy, = blocks("../tarsios/migration.md", "sh")
    execute(bash(legacy), dest, env)
    execute(["clang", "-fsyntax-only", "-fobjc-arc", "-I" + str(ROOT / "tup/tup-oc/tup/tup/Serializable"),
             "manual/TestAppUser.m"], dest, env, error="ARC forbids explicit message send")

    report.step(".NET 8 sync, async and wire bytes")
    dest, cmd = project("cs", "tarscsharp/quickstart", "Check.cs")
    execute(bash(cmd), dest, env, "1 Tars")
    require("App/Program.cs" in (GUIDE.parent / "tarscsharp/codec.md").read_text(),
            "C# codec guide must edit the active project entry")
    program = dest / "App/Program.cs"
    check, = blocks("../tarscsharp/codec.md", "csharp")
    marker = "src.WriteTo(stream);"
    require(marker in program.read_text(), "Missing C# writer")
    program.write_text(program.read_text().replace(marker, marker + "\n" + check))
    execute(["dotnet", "run", "--no-restore", "--project", "App"], dest, env, "1 Tars")

    dotnet_projects(cwd, env)
    report.step("Go, C, Swift and C# signed integer exchange")
    execute([sys.executable, "-B", SUITE / "wire.py"], cwd, env, "PASS signed wire")

    report.step("Windows example source with host C++ headers")
    source, = blocks("../tarscpp/windows.md", "cpp")
    (cwd / "probe.cpp").write_text(source)
    execute([compiler_path(), "--cpp_out=gen", GUIDE / "idl/modules/App.tars"], cwd)
    execute(["c++", "-std=c++17", "-Igen", *cpp_includes(), "-c", "probe.cpp"], cwd)

    report.step("Android application helper on JVM")
    dest, cmd = project("android", "tarsandroid/quickstart")
    shutil.copy(GUIDE / "UserService.tars", dest)
    execute(bash(cmd.splitlines()[0]), dest, env)
    source, = blocks("../tarsandroid/quickstart.md", "java")
    (dest / "HelloCall.java").write_text(source)
    jars = os.getenv("TARS_ANDROID_CP") or os.pathsep.join(
        str(ROOT / f"java/{name}/build/libs/{name}-2.0.0.jar") for name in ("tars-android", "tars-codec"))
    (dest / "Main.java").write_text('class Main { public static void main(String[] args) throws Exception {'
                                   'System.out.println(demo.HelloCall.run("127.0.0.1")); }}')
    execute(["javac", "--release", "8", "-cp", jars, "-d", ".", *dest.rglob("*.java")], dest, env)
    report.step("Kotlin calling generated Android Java proxies")
    kotlin, = blocks("../tarsandroid/client.md", "kotlin")
    (dest / "KotlinCall.kt").write_text(kotlin)
    stdlib = [jar for jar in java_cp().split(os.pathsep) if "kotlin-stdlib" in jar]
    kotlin_cp = os.pathsep.join([".", jars, *stdlib])
    execute([os.getenv("KOTLINC") or "kotlinc", "-cp", kotlin_cp, "KotlinCall.kt",
             *([] if stdlib else ["-include-runtime"]), "-d", "app.jar"], dest, env)
    with service("server", dest):
        execute(["java", "-cp", os.pathsep.join(("app.jar", kotlin_cp)), "demo.KotlinCallKt"],
                dest, env, "Hello, Tars")
        execute(["java", "-cp", "." + os.pathsep + jars, "Main"], dest, env, "Hello, Tars")
