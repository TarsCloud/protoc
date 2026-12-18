"""Reproduce the public quick start. Only the CI docs revision may override master."""
import os
from pathlib import Path
import re
import shlex
import subprocess
import tempfile

from checks.commands import blocks
from checks.core import rpc_slot, bash, execute, require, service


def checkout(root):
    setup, = [block for block in blocks("getting-started.md", "sh") if "TarsDocs.git" in block]
    exports, = [block for block in blocks("getting-started.md", "sh") if "export TARS_ROOT=" in block]
    require(exports.splitlines() == ['export TARS_ROOT="$PWD"', 'export TARSC_DEMO="$TARS_ROOT/protoc/tarsc"'],
            "Check both terminals' paths in getting-started.md")
    lines = setup.splitlines()
    require(len(lines) == 8 and lines[0].endswith("TarsCloud/TarsDocs.git docs") and
            lines[1].endswith("TarsCloud/TarsGo.git go") and
            lines[3].endswith("TarsCloud/protoc.git protoc") and
            "git -C protoc checkout --detach " in lines[4], "Unexpected standalone checkout")
    subprocess.run(shlex.split(lines[0]), cwd=root, check=True, timeout=300)
    sha = os.getenv("TARS_CLEAN_DOCS_SHA")
    if sha:
        require(re.fullmatch("[0-9a-f]{40}", sha), "Expected a full Git SHA")
        subprocess.run(["git", "-C", "docs", "fetch", "--depth=1", "origin", sha], cwd=root, check=True)
        subprocess.run(["git", "-C", "docs", "checkout", "--detach", sha], cwd=root, check=True)
    for key in ("TARSGO_DIR", "TARSC_EXECUTABLE", "TARSC_BIN", "TARS_ROOT", "TARSC_DEMO"):
        os.environ.pop(key, None)
    os.environ["GOWORK"] = "off"
    subprocess.run(bash("\n".join(lines[1:])), cwd=root, check=True, timeout=600)
    revisions = subprocess.check_output(
        ["git", "-C", "protoc", "rev-parse", "HEAD", "refs/tags/v1.1.0^{commit}"],
        cwd=root, text=True).splitlines()
    require(len(revisions) == 2 and revisions[0] == revisions[1],
            "Unexpected compiler revision")
    return exports


def run(root, exports):
    server, client = [b for b in blocks("demo/README.md", "sh") if b.startswith("bash docs/dev/tarsc/demo/run.sh ")]
    with rpc_slot(), service("server", root, bash(exports + server)):
        execute(bash(exports + client), root, expected="Hello, Tars 42")
    print("PASS clean checkout")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        run(root, checkout(root))
