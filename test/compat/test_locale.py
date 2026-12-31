"""Run the native packaged binary with isolated locale settings, without installing it."""
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import zipfile

ASSETS = Path(sys.argv[1]).resolve()
HOST = os.environ["EXPECTED_HOST"]
SPEC = json.loads((ASSETS / "tarsc.lock").read_text())
BASE = {k: v for k, v in os.environ.items()
        if k not in ("TARSC_LANG", "LC_ALL", "LC_MESSAGES", "LANG")}
SUFFIX = ".exe" if HOST.startswith("windows-") else ""
ALIASES = ("tars2c tars2cpp tars2go tars2py tars2python tars2android tars2node "
           "tars2java tars2php tars2cs tars2oc tarsmerge tars2case").split()
GENERATORS = ("go java android c cpp python typescript swift rust csharp node php objc kotlin").split()


def run(*args, tool="tarsc", status=0, **env):
    result = subprocess.run([root / (tool + SUFFIX), *args], cwd=root,
                            env=dict(BASE, **env), capture_output=True,
                            encoding="utf-8", timeout=30)
    output = result.stdout + result.stderr
    assert result.returncode == status, (tool, args, result.returncode, output)
    return output


def generate(lang):
    out = root / "out"
    out.mkdir()
    flags = [f"--{name}_out=out/{name}" for name in GENERATORS]
    log = run(*flags, "--manifest_out=out/files.json", "--descriptor_set_out=out/schema.json",
              "--dependency_out=out/files.d", "Example.tars", TARSC_LANG=lang)
    assert ("代码生成完成" if lang == "zh" else "Code generation complete") in log, log
    for name in GENERATORS:
        assert any((out / name).iterdir()), name
    files = {p.relative_to(out): p.read_bytes() for p in out.rglob("*") if p.is_file()}
    shutil.rmtree(out)
    return files


with tempfile.TemporaryDirectory(prefix="locale test ") as tmp:
    root = Path(tmp)
    with zipfile.ZipFile(ASSETS / SPEC["platforms"][HOST]["file"]) as archive:
        exe = Path(archive.extract("tarsc" + SUFFIX, root))
    exe.chmod(0o755)
    for alias in ALIASES:
        shutil.copyfile(exe, root / (alias + SUFFIX)).chmod(0o755)
    # No locale variables: verify the actual native UI preference independently.
    chinese = False
    if sys.platform == "win32":
        import ctypes
        chinese = (ctypes.windll.kernel32.GetUserDefaultUILanguage() & 0x3FF) == 4
    elif sys.platform == "darwin":
        import plistlib
        prefs = subprocess.run(["/usr/bin/defaults", "export", "-g", "-"], capture_output=True)
        if prefs.returncode == 0:
            languages = plistlib.loads(prefs.stdout).get("AppleLanguages") or [""]
            chinese = re.split("[-_]", languages[0].lower())[0] == "zh"
    assert ("版本:" if chinese else "Version:") in run("--version")
    assert "未知选项" in run("install", "--bad-option", TARSC_LANG="zh", status=1)
    assert "版本:" in run("--version", LANG="zh_TW.UTF-8")
    assert "Version:" in run("--version", LANG="zh_CN", LC_MESSAGES="en_US")
    assert "Version:" in run("--version", LANG="zh_CN", LC_ALL="C")
    assert "Version:" in run("--version", LANG="fr_FR")
    assert "--lang" in run("--lang=invalid", status=1)
    (root / "Invalid.tars").write_text("module Example { struct Bad { 0 require int id }; };")
    (root / "Example.tars").write_text("module Demo { struct Example { 0 require string name; }; };")
    for lang, other, version, usage, error in [
            ("en", "zh", "Version:", "Usage:", "expected ';'"),
            ("zh", "en", "版本:", "用法:", "字段后缺少")]:
        flag = "--lang=" + lang
        assert run(TARSC_LANG=lang) == run("--help", TARSC_LANG=lang)
        run("--cpp_out=.", TARSC_LANG=lang, status=1)
        run(flag, status=1)
        for name in ["tarsc", *ALIASES]:
            banner = run("--version", tool=name, TARSC_LANG=lang, LC_ALL=other)
            assert version + " " + SPEC["version"] in banner and "ruanshudong@qq.com" in banner, banner
            assert usage in run("--help", flag, tool=name, TARSC_LANG=other), name
            if name not in ("tarsmerge", "tars2case"):
                assert ("支持的语言列表" if lang == "zh" else "Supported languages") in run(
                    "--list-langs", flag, tool=name)
            if name != "tarsc":
                assert banner == run(flag, "--compat=" + name, "--version")
        for action in "case merge install uninstall resolve bundle share list use rollback upgrade check-update update-lock".split():
            assert usage in run(action, "--lang", lang, "--help"), action
        listing = run("--list-langs", flag)
        for name in GENERATORS:
            assert re.search(r"^  " + name + r"\s", listing, re.M), listing
        assert bool(re.search("[一-鿿]", listing)) == (lang == "zh"), listing
        assert error in run("--cpp_out=bad", "Invalid.tars", flag, status=1)
        (root / "help.args").write_text(flag + "\n--help\n")
        assert usage in run("@help.args", LANG=other)
    assert generate("en") == generate("zh")
    print("Locale and byte-for-byte generation checks passed:", HOST)
