"""Test the standalone installer with a temporary HTTP mirror and no system tarsc."""
from concurrent.futures import ThreadPoolExecutor
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
from tempfile import TemporaryDirectory
from threading import Thread

source = Path(__file__).resolve().parents[2]
dist = Path(sys.argv[1]).resolve()
windows = os.name == "nt"
env = {k: v for k, v in os.environ.items() if not k.startswith("TARSC_")}


def run(*args, error=None, **extra):
    result = subprocess.run([*command, *args], env={**env, **extra}, cwd=root,
                            capture_output=True, text=True, timeout=90)
    if error is not None:
        assert result.returncode and error in result.stderr, result
    else:
        assert result.returncode == 0, result
        return Path(result.stdout.strip()).resolve()


class Mirror(SimpleHTTPRequestHandler):
    def do_GET(self):
        downloads.append(self.path)
        super().do_GET()


with TemporaryDirectory(prefix="tarsc test ") as tmp:
    root = Path(tmp).resolve()
    scripts = root / "scripts"
    scripts.mkdir()
    lock = root / "tarsc.lock"
    shutil.copyfile(dist / lock.name, lock)
    spec = json.loads(lock.read_text())
    for name in ("install-tarsc.sh", "install-tarsc.ps1"):
        shutil.copyfile(source / "scripts" / name, scripts / name)
    if windows:
        command = ["powershell.exe", "-NoProfile", "-NonInteractive", "-File", scripts / "install-tarsc.ps1"]
        resolve, assets = "-Resolve", "-Assets"
    else:
        command = ["sh", scripts / "install-tarsc.sh"]
        resolve, assets = "--resolve", "--assets"
    ensure = "-Ensure" if windows else "--ensure"
    env["TARSC_CACHE_DIR"] = str(root / "cache")
    env["NO_PROXY"] = "127.0.0.1"
    env["no_proxy"] = "127.0.0.1"
    mirror = root / "mirror"
    version = mirror / ("v" + spec["version"])
    version.mkdir(parents=True)
    for entry in spec["platforms"].values():
        shutil.copyfile(dist / entry["file"], version / entry["file"])
    downloads = []
    server = ThreadingHTTPServer(("127.0.0.1", 0), partial(Mirror, directory=str(mirror)))
    env["TARSC_MIRROR"] = "http://127.0.0.1:" + str(server.server_port)
    Thread(target=server.serve_forever, daemon=True).start()
    try:
        run(resolve, error="install-tarsc")
        run(ensure, TARSC_AUTO_INSTALL="0", error="install-tarsc")
        run(ensure, TARSC_OFFLINE="1", error="Offline")
        run(ensure, TARSC_EXECUTABLE=str(lock), error="SHA256")
        assert downloads == [] and not (root / "cache").exists()
        tool = run(ensure)
        assert tool.is_file() and root in tool.parents
        assert run(resolve) == run() == run(ensure, TARSC_AUTO_INSTALL="0") == tool
        assert len(downloads) == 1, downloads
        assert run(resolve, TARSC_EXECUTABLE=str(tool)) == tool
        run(resolve, TARSC_EXECUTABLE=str(lock), error="SHA256")
        assert run(resolve, PATH=str(tool.parent) + os.pathsep + env["PATH"],
                   TARSC_CACHE_DIR=str(root / "unused")) == tool
        stale = root / "stale"
        stale.mkdir()
        bad = stale / tool.name
        bad.write_bytes(b"wrong compiler")
        bad.chmod(0o755)
        assert run(resolve, PATH=str(stale) + os.pathsep + env["PATH"]) == tool
        run(resolve, TARSC_EXECUTABLE=str(bad), error="SHA256")
        run(resolve, TARSC_EXECUTABLE=str(tool), TARSC_BIN=str(bad), error="Conflicting")
        # Corrupt an archive for a new install. The previous cache must be intact.
        (version / Path(downloads[0]).name).write_bytes(b"corrupt")
        run(ensure, TARSC_CACHE_DIR=str(root / "fresh"), error="SHA256")
        assert run(resolve, TARSC_OFFLINE="1") == tool
        with ThreadPoolExecutor(2) as pool:
            paths = list(pool.map(lambda _: run(assets, str(dist), TARSC_OFFLINE="1", TARSC_AUTO_INSTALL="0",
                                               TARSC_CACHE_DIR=str(root / "fresh")), range(2)))
        assert paths[0] == paths[1] and paths[0].read_bytes() == tool.read_bytes()
        assert len(downloads) == 2
        print("Bootstrap download, offline reuse, integrity and concurrent installation passed")
    finally:
        server.shutdown()
        server.server_close()
