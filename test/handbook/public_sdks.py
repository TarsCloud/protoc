"""Verify what a developer can build with the public SDK revisions in versions.md."""
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

from checks.commands import blocks
from checks.core import DEMO, GUIDE, PROTOC, bash, execute, require


def public(root):
    page = (GUIDE / "versions.md").read_text()
    java = re.search(r"TarsCloud/TarsJava/tree/([a-f0-9]{40})", page)
    require(java, "Missing public TarsJava revision")
    script, = [s for s in blocks("versions.md", "sh") if "TarsTup.git tup" in s]
    subprocess.run(bash(script), cwd=root, check=True, timeout=300)
    tup_sha = subprocess.check_output(["git", "-C", "tup", "rev-parse", "HEAD"], cwd=root, text=True).strip()
    require("TarsCloud/TarsTup/tree/" + tup_sha in page, "Public TarsTup checkout differs from guide")
    sdk = root / "java"
    subprocess.run(["git", "init", "-q", sdk], check=True)
    subprocess.run(["git", "fetch", "--depth=1", "https://github.com/TarsCloud/TarsJava.git", java[1]],
                   cwd=sdk, check=True, timeout=300)
    subprocess.run(["git", "checkout", "--detach", "FETCH_HEAD"], cwd=sdk, check=True)
    for path in ("java/tars-android", "java/tars-codec", "tup/tup-swift"):
        require(not (root / path).exists(), "Recheck platform support for " + path)
    require((root / "tup/tup-oc/tup/tup/Serializable/JceObjectV2.h").is_file(), "Legacy header changed")
    print("Public dependency limits verified", java[1], tup_sha, flush=True)
    subprocess.run(["go", "build", "-o", root / "tarsc", "./cmd/tarsc"], cwd=PROTOC, check=True)
    env = dict(os.environ, TARS_ROOT=str(root), TARSC_DEMO=str(root / "tarsc"),
               PATH=str(root) + os.pathsep + os.environ["PATH"], CFLAGS="-funsigned-char")
    shutil.copy(GUIDE / "Hello.tars", root)
    shutil.copy(DEMO / "check.c", root)
    cmake, = blocks("../tarsc-runtime/c.md", "cmake")
    (root / "CMakeLists.txt").write_text(cmake)
    command, = blocks("../tarsc-runtime/c.md", "sh")
    execute(bash(command), root, env)
    require("100% tests passed" in (root / "command.log").read_text(), "Missing CTest result")
    if sys.platform == "darwin":
        for target in ("swift", "objc"):
            execute(["bash", DEMO / "run.sh", target], root, env, "1 Tars")
    print("PASS public SDK examples", sys.platform)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        public(Path(tmp))
