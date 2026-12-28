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
        assert not result.stdout.strip(), result
        return result.stderr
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
        # Missing optional assets allow online fallback, but not in offline mode.
        local = root / "local packages"
        local.mkdir()
        report = run(ensure, TARSC_OFFLINE="1", TARSC_ASSETS_DIR=str(local), error="Offline")
        assert "TARSC_ASSETS_DIR" in report and "TARSC_MIRROR" in report and assets in report
        assert not downloads
        tool = run(ensure, TARSC_ASSETS_DIR=str(local))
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
        name = Path(downloads[0]).name
        cnb_name = name.replace("tarsc-v", "tarsc-", 1)
        cache = str(root / "local cache")
        local_env = dict(TARSC_ASSETS_DIR=str(local), TARSC_CACHE_DIR=cache)
        shutil.copyfile(dist / name, local / cnb_name)
        run(resolve, error="Missing tarsc", **local_env)
        run(ensure, TARSC_AUTO_INSTALL="0", error="Missing tarsc", **local_env)
        (local / name).write_bytes(b"wrong local package")
        report = run(ensure, error="SHA256", **local_env)
        assert name in report and not Path(cache).exists()
        # An explicit directory wins over both environment filenames.
        explicit = run(assets, str(dist), TARSC_OFFLINE="1", **local_env)
        assert explicit.read_bytes() == tool.read_bytes()
        (local / name).unlink()
        local_env["TARSC_CACHE_DIR"] = str(root / "cnb cache")
        assert run(ensure, TARSC_OFFLINE="1", **local_env).read_bytes() == tool.read_bytes()
        shutil.copyfile(dist / name, local / name)
        local_env["TARSC_CACHE_DIR"] = str(root / "locked cache")
        assert run(ensure, **local_env).read_bytes() == tool.read_bytes()
        assert len(downloads) == 1
        # Corrupt an archive for a new install. The previous cache must be intact.
        (version / Path(downloads[0]).name).write_bytes(b"corrupt")
        run(ensure, TARSC_CACHE_DIR=str(root / "fresh"), error="SHA256")
        assert run(resolve, TARSC_OFFLINE="1") == tool
        with ThreadPoolExecutor(2) as pool:
            paths = list(pool.map(lambda _: run(assets, str(dist), TARSC_OFFLINE="1", TARSC_AUTO_INSTALL="0",
                                               TARSC_CACHE_DIR=str(root / "fresh")), range(2)))
        assert paths[0] == paths[1] and paths[0].read_bytes() == tool.read_bytes()
        assert len(downloads) == 2
        report = run(ensure, TARSC_MIRROR=env["TARSC_MIRROR"] + "/missing",
                     TARSC_CACHE_DIR=str(root / "failed"), error="Download failed")
        for value in (name, spec["version"], "Reason:", "TARSC_ASSETS_DIR", "TARSC_MIRROR", assets):
            assert value in report, report
        if "-dev" not in spec["version"]:
            assert "https://maven.cnb.cool/" in report and cnb_name in report
        print("Bootstrap download, local assets, diagnostics, integrity and concurrent installation passed")
    finally:
        server.shutdown()
        server.server_close()
