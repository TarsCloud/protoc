"""Exercise the independent examples without sharing generated files between projects."""
import os
import shutil

from checks import report
from checks.commands import blocks
from checks.core import GUIDE, bash, compiler_path, execute, require


def swift_targets(root, env):
    report.step("Swift two package targets with duplicate User")
    work = root / "teams"
    work.mkdir()
    page = "../tarsios/modules.md"
    account, billing = blocks(page, "cpp")
    package, main = blocks(page, "swift")
    for name, text in (("Account.tars", account), ("Billing.tars", billing),
                       ("Package.swift", package), ("main.swift", main)):
        (work / name).write_text(text)
    script, = blocks(page, "sh")
    execute(bash(script), work, env, "-1")
    command = [compiler_path(), "--swift_out=codec_only,namespaced:bad", "Account.tars"]
    if os.getenv("TARS_HANDBOOK_BASELINE") == "1.1.0-dev.2":
        execute(command, work, env)
        require("public struct User:" in (work / "bad/Account/AccountTypes.swift").read_text(),
                "dev.2 should ignore namespaced for codec_only")
    else:
        execute(command, work, env, error="namespaced requires models_only")
    # A single target with both files must reproduce the documented diagnostic.
    (work / "Sources/Join/main.swift").write_text("print(1)\n")
    for name in ("Billing", "Account"):
        source, = (work / ("Sources/" + name + "API")).rglob("*.swift")
        shutil.copy(source, work / "Sources/Join")
    execute(["swift", "build"], work, env, error="invalid redeclaration of 'User'")


def dotnet_projects(root, env):
    report.step(".NET shared library, local adapter, out and async errors")
    work = root / "solution"
    work.mkdir()
    for name in ("Hello.tars", "UserService.tars"):
        shutil.copy(GUIDE / name, work)
    page = "../tarscsharp/projects.md"
    init, run = blocks(page, "sh")
    source, = blocks(page, "csharp")
    execute(bash(init), work, env)
    (work / "Client/Program.cs").write_text(source)
    execute(bash(run), work, env, "42 Tars 3")
    require("async binding required" in (work / "command.log").read_text().splitlines(),
            "Missing unbound async exception")
