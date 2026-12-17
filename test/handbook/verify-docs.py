import argparse
import os
import signal
import subprocess
import tempfile
import time
import zipfile
from pathlib import Path

from checks.boundaries import boundaries
from checks.compatibility import compatibility
from checks.core import DEMO, DOCS, LOCAL, PROTOC, ROOT, RPC, baseline
from checks.documentation import documentation
from checks.negative import negative
from checks.projects import build, multi_file, orders, projects
from checks import report
from checks.runtime import runtime
from checks.snippets import snippets


def cancel(signum, frame):
    for sig in (signal.SIGTERM, signal.SIGHUP, signal.SIGINT):
        signal.signal(sig, signal.SIG_IGN)
    raise SystemExit(128 + signum)


def main(tmp):
    for sig in (signal.SIGTERM, signal.SIGHUP, signal.SIGINT):
        signal.signal(sig, cancel)
    checks = {"docs": documentation, "boundaries": boundaries, "orders": orders, "projects": projects, "snippets": snippets, "multi-file": multi_file,
              "negative": negative, "compatibility": compatibility, "build": build}
    targets = (*checks, *LOCAL, *RPC)
    # PR subset of negative, already covered by the full target.
    checks["negative-core"] = lambda cwd: negative(cwd, portable=True)
    parser = argparse.ArgumentParser()
    parser.add_argument("targets", nargs="+", choices=("all", "negative-core", *targets))
    args = parser.parse_args()
    if not (DEMO / "run.sh").is_file():
        parser.error(f"Missing {DEMO / 'run.sh'}. Set TARS_DOCS_DIR to the Tars docs checkout.")
    os.environ.update(TARS_ROOT=str(ROOT), TARS_DOCS_DIR=str(DOCS))
    if not (os.getenv("TARSC_DEMO") or os.getenv("TARSC_EXECUTABLE")) and args.targets != ["build"]:
        binary = str(Path(tmp) / "tarsc")
        subprocess.run(["go", "build", "-o", binary, "./cmd/tarsc"], cwd=PROTOC, check=True)
        os.environ["TARSC_DEMO"] = binary
        os.environ["TARS_HANDBOOK_BASELINE"] = "current"
    if "all" not in args.targets:
        targets = args.targets
    path = os.environ.pop("TARS_HANDBOOK_REPORT", None)
    if list(targets) != ["build"]:
        try:
            os.environ["TARS_HANDBOOK_BASELINE"] = baseline()
        except (RuntimeError, OSError, subprocess.SubprocessError) as exc:
            parser.error(str(exc))
    result = report.start(path, targets)
    report.save(path, result)
    failed = []
    for name in targets:
        started = time.monotonic()
        report.begin(name)
        status = "interrupted"
        try:
            with tempfile.TemporaryDirectory(prefix="tars-check-") as tmp:
                if name in checks:
                    checks[name](Path(tmp))
                else:
                    runtime(name, Path(tmp))
            status = "passed"
            print(f"PASS {name}", flush=True)
        except (OSError, RuntimeError, subprocess.SubprocessError, ValueError, IndexError, KeyError, StopIteration, zipfile.BadZipFile) as exc:
            print(f"FAIL {name}: {exc}", flush=True)
            status = "failed"
            failed.append(name)
        finally:
            cases = report.finish(status)
            if result is not None:
                result["results"][name] = {"status": status, "cases": cases, "seconds": round(time.monotonic()-started, 3)}
                report.save(path, result)
    print(f"{len(targets)-len(failed)}/{len(targets)} passed", flush=True)
    return int(bool(failed))


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="handbook-compiler-") as tmp:
        raise SystemExit(main(tmp))
