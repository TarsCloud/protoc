import argparse
from contextlib import nullcontext
import os
import signal
import subprocess
import tempfile
import time
import zipfile
from pathlib import Path

from checks.boundaries import boundaries
from checks.compatibility import compatibility
from checks.core import DEMO, DOCS, LOCAL, PROTOC, ROOT, RPC, baseline, rpc_slot
from checks.documentation import documentation
from checks.negative import negative
from checks.projects import build, multi_file, orders, projects
from checks import report
from checks.platforms import platforms, sdk_guides
from checks.runtime import runtime
from checks.snippets import snippets


def cancel(signum, frame):
    for sig in (signal.SIGTERM, signal.SIGHUP, signal.SIGINT):
        signal.signal(sig, signal.SIG_IGN)
    raise SystemExit(128 + signum)


def main(tmp):
    # Handbook probes match English warning, failure and version-manager messages.
    os.environ["TARSC_LANG"] = "en"
    for sig in (signal.SIGTERM, signal.SIGHUP, signal.SIGINT):
        signal.signal(sig, cancel)
    checks = {"docs": documentation, "boundaries": boundaries, "orders": orders, "projects": projects, "snippets": snippets, "multi-file": multi_file,
              "negative": negative, "compatibility": compatibility, "build": build,
              "sdk-guides": sdk_guides, "platforms": platforms}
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
    counts = dict(passed=0, partial=0, skipped=0, failed=0)
    for name in targets:
        started = time.monotonic()
        report.begin(name)
        status = "interrupted"
        try:
            slot = rpc_slot() if name in (*RPC, "negative", "negative-core", "platforms",
                                           "orders", "projects", "snippets") else nullcontext()
            with slot, tempfile.TemporaryDirectory(prefix="tars-check-") as tmp:
                if name in checks:
                    checks[name](Path(tmp))
                else:
                    runtime(name, Path(tmp))
            status = report.outcome(report.finish("passed"))
            print(f"{'PASS' if status == 'passed' else status.upper()} {name}", flush=True)
        except (OSError, RuntimeError, subprocess.SubprocessError, ValueError, IndexError, KeyError, StopIteration, zipfile.BadZipFile) as exc:
            print(f"FAIL {name}: {exc}", flush=True)
            status = "failed"

        finally:
            cases = report.finish(status)
            if status in counts:
                counts[status] += 1
            if status == "skipped":
                cases = cases[1:]
            if result is not None:
                result["counts"] = counts
                result["results"][name] = {"status": status, "cases": cases, "seconds": round(time.monotonic()-started, 3)}
                report.save(path, result)
    for state in ("skipped", "partial", "failed"):
        if counts[state]:
            print(f"{counts[state]} {state}")
    print(f"{counts['passed']}/{len(targets)} passed", flush=True)
    strict = os.getenv("TARS_REQUIRE_COMPLETE") == "1"
    return int(bool(counts["failed"]) or (strict and counts["passed"] != len(targets)))


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="handbook-compiler-") as tmp:
        raise SystemExit(main(tmp))
