"""Build the same interop project twice and swap clients across generations."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

import reference
from baseline import sha
from test_go_python import port, root, run, server

languages = ("rust", "java", "cpp")


def check(work, lang, candidate, protocols=False):
    endpoint = port()
    if lang in reference.SOURCES:
        legacy = reference.build(root, work, lang)
    else:
        legacy = Path(os.getenv("LEGACY_TARS2CPP", root / "cpp/build/bin/tars2cpp")).resolve()
    if legacy.samefile(candidate) or sha(legacy) == sha(candidate):
        raise ValueError("Reference and candidate must be distinct")
    print(lang, "legacy SHA256", sha(legacy), flush=True)
    dirs = {}
    for version, compiler in [("old", legacy), ("new", candidate)]:
        base = work / lang / version
        interop = base / "protoc/test/interop"
        dest = dirs[version] = interop / lang
        shutil.copytree(root / "protoc/test/interop" / lang, dest,
                        ignore=shutil.ignore_patterns("build", "target", "gen", "*.log"))
        for name in ["env.sh", "common.tars", "complex.tars"]:
            shutil.copy(root / "protoc/test/interop" / name, interop)
        if lang == "rust":
            (base / "rust").symlink_to(os.getenv("TARSRUST_DIR", root / "rust"))
        args = ["--legacy"] if version == "old" else []
        if lang == "cpp":
            conf = dest / "server.conf"
            conf.write_text(conf.read_text().replace("19101", str(endpoint)))
            if version == "old":
                args = ["--legacy", legacy]
        run(dest, "bash", "build.sh", *args, env=dict(os.environ, TARSC_EXECUTABLE=str(compiler)))
    addr = ["127.0.0.1", str(endpoint)]
    for client, service in [("old", "new"), ("new", "old")]:
        with server(dirs[service], endpoint, "bash", "run_server.sh", *addr):
            result = run(dirs[client], "bash", "run_client.sh", *addr, stdout=subprocess.PIPE)
            assert lang.upper() + "_CLIENT_OK" in result.stdout, result.stdout
            if protocols:
                probe = root / "protoc/test/interop/extended/protocols.py"
                run(dirs[client], os.getenv("TARSPYTHON_BIN", "python3"), probe, lang, *addr)
        print(lang, client, "client ->", service, "server passed", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--language", choices=languages, action="append")
    parser.add_argument("--protocols", action="store_true",
                        help="also probe TUP and JSON on both generations with updated runtimes")
    args = parser.parse_args()
    tool = Path(os.environ["TARSC_EXECUTABLE"]).resolve(strict=True)
    if os.getenv("TARSC_BIN") and not tool.samefile(os.environ["TARSC_BIN"]):
        parser.error("Conflicting TARSC_BIN")
    os.environ.pop("TARSC_BIN", None)
    os.environ.setdefault("TARSJAVA_DIR", str(root / "java"))
    os.environ.setdefault("TARSCPP_DIR", str(root / "cpp"))
    print("Candidate SHA256", sha(tool), flush=True)
    with tempfile.TemporaryDirectory() as tmp:
        for language in dict.fromkeys(args.language or languages):
            check(Path(tmp), language, tool, args.protocols)
