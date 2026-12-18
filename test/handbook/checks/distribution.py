"""Check the documented release commands without touching a real user profile."""
import hashlib
import json
import os
import platform
import shutil
import subprocess
import zipfile
from pathlib import Path

from checks.commands import blocks
from checks.core import GUIDE, PROTOC, bash, execute, has_version, require


def distribution(cwd, binary, current):
    work = cwd / "distribution"
    assets = work / "assets"
    assets.mkdir(parents=True)
    shutil.copy(GUIDE / "Hello.tars", work)
    arch = {"aarch64": "arm64", "x86_64": "amd64", "armv7l": "armv7"}.get(platform.machine(), platform.machine())
    host = platform.system().lower() + "-" + arch
    name = f"tarsc-v1.0.0-{host}.zip"
    archive = assets / name
    alternate = Path(binary)
    if current:
        alternate = work / "alternate"
        release = os.getenv("TARS_HANDBOOK_TARSC_1_0_0")
        if release:
            alternate = Path(release).resolve(strict=True)
        elif shutil.which("go"):
            subprocess.run(["go", "build", "-ldflags", "-X main.Version=1.0.0",
                            "-o", alternate, "./cmd/tarsc"], cwd=PROTOC, check=True, timeout=180)
        else:
            # Minimal offline images can exercise PATH selection without a Go toolchain.
            alternate.write_text('#!/bin/sh\nif [ "$1" = --version ]; then echo "版本: 1.0.0"; exit; fi\n'
                                 'exec "$BOOTSTRAP" "$@"\n')
            alternate.chmod(0o755)
    with zipfile.ZipFile(archive, "w") as z:
        z.write(alternate, "tarsc")
    digest = hashlib.sha256(alternate.read_bytes()).hexdigest()
    asset = {"file": name, "binary_sha256": digest, "sha256": hashlib.sha256(archive.read_bytes()).hexdigest()}
    (work / "tarsc.lock").write_text(json.dumps({"version": "1.0.0", "platforms": {host: asset}}))
    # A wrapper has a different digest, so resolve must unpack the offline asset.
    launcher = work / "tarsc"
    launcher.write_text('#!/bin/sh\nexec "$BOOTSTRAP" "$@"\n')
    launcher.chmod(0o755)
    env = dict(os.environ, HOME=str(work), TARSC_OFFLINE="1", TARSC_CACHE_DIR=str(work / "cache"),
               TARSC_BIN="", TARSC_EXECUTABLE="", BOOTSTRAP=binary, PATH=str(work) + ":/usr/bin:/bin")
    execute(bash(blocks("examples.md", "sh")[-1]), work, env)
    cached = work / "cache/1.0.0" / host / digest / "tarsc"
    require(cached.is_file() and (work / "gen/java/testapp/HelloPrx.java").is_file(), "Offline CI failed")
    if not current:
        return
    install, switch, bundle = blocks("versions.md", "bash")
    active = work / ".tars/bin"
    before, after = switch.split("tarsc rollback")
    probe = """
    test "$(command -v tarsc)" = "$HOME/.tars/bin/tarsc" || { echo "Managed PATH mismatch"; exit 1; }
    tarsc --version > "$phase.version" 2>&1
    cp "$(command -v tarsc)" "$phase.bin"
    tarsc --cpp_out="$phase" Hello.tars
    """
    # Keep the shell's PATH and hashed command lookup across all transitions.
    execute(bash("\n".join([install, "phase=installed", probe,
                             'if tarsc rollback; then exit 1; fi',
                             'if tarsc use 9.9.9; then exit 1; fi',
                             before, "phase=selected", probe, "tarsc rollback" + after,
                             "phase=restored", probe, bundle])), work, env)
    for phase in ("installed", "selected", "restored"):
        expected = alternate if phase == "selected" else Path(binary)
        require((work / f"{phase}.bin").read_bytes() == expected.read_bytes()
                and (work / phase / "Hello.h").is_file(), f"Wrong compiler during {phase}")
    original = (work / "installed.version").read_text()
    selected = (work / "selected.version").read_text()
    require(has_version(selected, "1.0.0") and selected != original
            and (work / "restored.version").read_text() == original, "Incorrect managed --version")
    log = (work / "command.log").read_text()
    require("no previous version" in log and "version not installed" in log
            and "1.0.0@" + digest in log, "Missing version diagnostics")
    require((work / "stage/tarsc-sdk" / host / "binary.sha256").read_text().strip() == digest,
            "Invalid bundle")
    cached.unlink()
    cached.write_bytes(b"damaged")
    execute([binary, "use", "1.0.0"], work, env, error="not installed|mismatch|invalid|checksum")
    require((active / "tarsc").read_bytes() == Path(binary).read_bytes(), "Corrupt cache activated")
    execute([binary, "uninstall"], work, env)
    require(not active.is_symlink() and cached.exists(), "Managed uninstall removed cache or left link")
