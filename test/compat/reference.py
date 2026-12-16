"""Read the pinned generator and corpus from Git objects, never the working tree."""
import os
from pathlib import Path
import subprocess
import zipfile

LOCK = Path(__file__).with_name("runtimes.lock")
REVISIONS = {row.split()[0]: row.split()[2] for row in LOCK.read_text().splitlines()}
SOURCES = {"java": "tools/protoc", "rust": "protoc"}
CORPUS = {"java": "core/src/main/resources", "rust": "examples/interop/idl"}


def extract(workspace, temp, language, subdir):
    base = Path(os.getenv("TARSC_REFERENCE_ROOT", workspace)).resolve()
    repo = base / language
    revision = REVISIONS[language]
    target = temp / "reference" / language / subdir
    target.mkdir(parents=True)
    archive = target.with_suffix(".zip")
    if not (repo / ".git").exists():
        raise RuntimeError(f"Set TARSC_REFERENCE_ROOT to the locked Git checkouts. Missing {repo}")
    command = ["git", "-C", repo, "archive", "--format=zip", "-o", archive, f"{revision}:{subdir}"]
    if subprocess.run(command).returncode:
        raise RuntimeError(f"Missing {language} reference {revision}. Fetch that commit in {repo}")
    with zipfile.ZipFile(archive) as source:
        source.extractall(target)
    archive.unlink()
    return target


def build(workspace, temp, language):
    source = extract(workspace, temp, language, SOURCES[language])
    tool = temp / (language + "-old")
    subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-o", tool, "./cmd/tarsc"],
                   cwd=source, check=True, timeout=180, env=dict(os.environ, GOWORK="off"))
    print(language, "reference", REVISIONS[language], flush=True)
    return tool
