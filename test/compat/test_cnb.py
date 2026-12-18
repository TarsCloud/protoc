"""Exercise the Maven layout offline against a temporary file repository."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts/release"))
import cnb


with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    repo = root / "repo"
    cnb.REPO = repo.as_uri() + "/"
    platforms = {}
    for system in ("linux", "windows", "darwin"):
        for arch in ("amd64", "arm64", "armv7") if system == "linux" else ("amd64", "arm64"):
            host = f"{system}-{arch}"
            archive = root / f"tarsc-v1.2.3-{host}.zip"
            with zipfile.ZipFile(archive, "w") as z:
                z.writestr("tarsc.exe" if system == "windows" else "tarsc", host)
            platforms[host] = dict(file=archive.name,
                                   sha256=hashlib.sha256(archive.read_bytes()).hexdigest(),
                                   binary_sha256=hashlib.sha256(host.encode()).hexdigest())
    lock = root / "tarsc.lock"
    lock.write_text(json.dumps(dict(version="1.2.3", platforms=platforms)))
    key = root / "key"
    sig = root / "tarsc.lock.sig"
    subprocess.run(["openssl", "genpkey", "-algorithm", "Ed25519", "-out", key], check=True)
    public = subprocess.check_output(["openssl", "pkey", "-in", key, "-pubout", "-outform", "DER"])
    subprocess.run(["openssl", "pkeyutl", "-sign", "-rawin", "-inkey", key,
                    "-in", lock, "-out", sig], check=True)
    cnb.deploy(root, "v1.2.3", public[-32:].hex())
    out = repo / "tars/tarsc/1.2.3"
    assert (out / "tarsc-1.2.3.lock").read_bytes() == lock.read_bytes()
    assert (out / "tarsc-1.2.3-signature.sig").read_bytes() == sig.read_bytes()
    for host, asset in platforms.items():
        assert (out / f"tarsc-1.2.3-{host}.zip").read_bytes() == (root / asset["file"]).read_bytes()

    (root / platforms["linux-amd64"]["file"]).write_bytes(b"corrupt")
    try:
        cnb.deploy(root, "v1.2.3", public[-32:].hex())
    except ValueError as error:
        assert "bad archive" in str(error)
    else:
        raise AssertionError("accepted a corrupted ZIP")
