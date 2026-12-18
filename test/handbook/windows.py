"""Native MSVC compile and cross-volume source marker regression."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

from checks.commands import blocks
from checks.core import GUIDE, PROTOC, require


def locked(work, commands):
    # The public SDK predates locks. Use the same resolver as the SDK in a temporary copy.
    sdk = work / "locked sdk"
    for folder in ("servant/tup", "util/include"):
        shutil.copytree(Path(os.environ["TARSCPP_DIR"]) / folder, sdk / folder)
    (sdk / "scripts").mkdir()
    shutil.copy(PROTOC / "scripts/install-tarsc.ps1", sdk / "scripts")
    arch = (os.environ.get("PROCESSOR_ARCHITEW6432") or os.environ["PROCESSOR_ARCHITECTURE"]).lower()
    platform = "windows-" + arch
    tool = Path(shutil.which("tarsc.exe"))
    sha = hashlib.sha256(tool.read_bytes()).hexdigest()
    entry = {"file": "tarsc-v1.1.2-" + platform + ".zip", "sha256": "0" * 64, "binary_sha256": sha}
    lock = sdk / "tarsc.lock"
    lock.write_text(json.dumps({"version": "1.1.2", "platforms": {platform: entry}}))
    # Exercise the compiler on PATH before populating the isolated fallback cache.
    cmd = ["pwsh", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'\n" + commands]
    cache = work / "compiler cache"
    env = dict(os.environ, TARSCPP_DIR=str(sdk), TARSC_CACHE_DIR=str(cache),
               TARSC_EXECUTABLE="", TARSC_BIN="", TARSC_LANG="en")
    subprocess.run(cmd, cwd=work, env=env, check=True)
    require((work / "probe.obj").is_file(), "Missing MSVC object")
    folder = cache / "1.1.2" / platform / sha
    folder.mkdir(parents=True)
    shutil.copy(tool, folder)
    wrong = work / "wrong"
    wrong.mkdir()
    (wrong / "tarsc.exe").write_bytes(b"incorrect tool on PATH")
    env.update(TARSC_LANG="zh", PATH=str(wrong) + os.pathsep + os.environ["PATH"])
    (work / "probe.obj").unlink()
    (work / "gen/App.h").unlink()
    subprocess.run(cmd, cwd=work, env=env, check=True)
    require((work / "probe.obj").is_file(), "Locked SDK compile failed")
    env["TARSC_EXECUTABLE"] = str(wrong / "tarsc.exe")
    failure = subprocess.run(cmd, cwd=work, env=env, capture_output=True)
    require(failure.returncode != 0 and b"SHA256 mismatch" in failure.stderr,
            "Bad explicit override must fail before generation")


def windows(work):
    source, = blocks("../tarscpp/windows.md", "cpp")
    commands, = blocks("../tarscpp/windows.md", "powershell")
    (work / "probe.cpp").write_text(source)
    shutil.copy(GUIDE / "idl/modules/App.tars", work)
    locked(work, commands)
    drive = next(ch + ":" for ch in "ZYXWVUTSR" if not Path(ch + ":/").exists())
    dest = work / "other volume"
    dest.mkdir()
    subprocess.run(["subst", drive, str(dest)], check=True)
    try:
        for _ in range(2):
            subprocess.run(["tarsc.exe", "--cpp_out=" + drive + "/gen", str(work / "App.tars")],
                           cwd=work, check=True)
        other = (dest / "gen/App.h").read_bytes().splitlines()
        original = (work / "gen/App.h").read_bytes().splitlines()
        require(other[0].startswith(b"// tarsc source-id:") and other[0] != original[0]
                and other[1:] == original[1:], "Unexpected cross-volume output")
    finally:
        subprocess.run(["subst", drive, "/D"], check=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="Tars example ") as tmp:
        windows(Path(tmp))
