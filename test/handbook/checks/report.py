"""Opt-in machine-readable results. Never capture environment variables or service logs."""
import hashlib
import json
import os
import subprocess
from pathlib import Path

from checks.core import DOCS, PROTOC, ROOT, compiler_path, javac_path


def version(*args):
    try:
        output = subprocess.check_output(args, stderr=subprocess.STDOUT, text=True, timeout=10)
        return output.strip() or None
    except (OSError, subprocess.SubprocessError):
        return None


def start(path, targets):
    if not path:
        return None
    repos = {"docs": DOCS, "protoc": PROTOC}
    for name in ("go", "cpp", "java", "python", "nodejs", "rust", "php", "tup"):
        repos[name] = Path(os.getenv(f"TARS{name.upper()}_DIR") or ROOT / name)
    revisions = {}
    dirty = {}
    for name, root in repos.items():
        if (root / ".git").exists():
            revisions[name] = version("git", "-C", root, "rev-parse", "HEAD")
            try:
                dirty[name] = bool(subprocess.check_output(
                    ["git", "-C", root, "status", "--porcelain", "--untracked-files=normal"],
                    stderr=subprocess.DEVNULL, timeout=15))
            except (OSError, subprocess.SubprocessError):
                dirty[name] = None
    report = {"dirty": dirty, "baseline": os.getenv("TARS_HANDBOOK_BASELINE"), "targets": list(targets), "results": {}, "revisions": revisions,
              "tools": {"go": version("go", "version"), "node": version("node", "--version"),
                        "javac": version(javac_path(), "-version"), "python": version(os.getenv("TARSPYTHON_BIN", "python3"), "-V"),
                        "rustc": version("rustc", "--version")}}
    tools = report["tools"]
    if "platforms" in targets:
        tools["dotnet"] = version("dotnet", "--version")
        tools["cmake"] = version("cmake", "--version")
        tools["clang"] = version("clang", "--version")
    if "kotlin" in targets:
        tools["kotlin"] = version(os.getenv("KOTLINC", "kotlinc"), "-version")
    if "cpp" in targets or "projects" in targets or "orders" in targets:
        tools["cpp"] = version(os.getenv("CXX", "c++"), "--version")
    if "swift" in targets:
        tools["swift"] = version("swiftc", "--version")
    if "csharp" in targets:
        tools["mono"] = version("mono", "--version")
        csc = ["mono", os.environ["CSC_EXE"]] if os.getenv("CSC_EXE") else ["csc"]
        tools["roslyn"] = version(*csc, "-version")
    if "php" in targets:
        tools["php"] = version(os.getenv("TARSPHP_BIN", "php"), "-r",
                               'echo PHP_VERSION, " phptars ", phpversion("phptars") ?: "unknown";')
    if os.getenv("NODE_TEST_ROOT"):
        for package in ("typescript", "@tars/rpc", "@tars/stream"):
            manifest = Path(os.environ["NODE_TEST_ROOT"]) / "node_modules" / package / "package.json"
            try:
                tools[package] = json.loads(manifest.read_text()).get("version")
            except (OSError, ValueError):
                tools[package] = None
    if list(targets) != ["build"]:
        binary = Path(compiler_path())
        report["compiler"] = {"version": version(binary, "--version"),
                              "sha256": hashlib.sha256(binary.read_bytes()).hexdigest()}
    return report


def save(path, report):
    if report is not None:
        Path(path).write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")


# Targets run sequentially. Close the previous step when the next one starts.
_cases = []
_active = None


def begin(name):
    _cases.clear()
    step(name)


def step(name):
    global _active
    finish("passed")
    _active = {"name": name}
    _cases.append(_active)


def current_case(name):
    profile = os.environ["TARS_HANDBOOK_BASELINE"]
    if profile == "current":
        step(name)
        return True
    skip(name, f"historical baseline {profile}")
    return False


def skip(name, reason):
    print(f"SKIP {name} ({reason})", flush=True)
    _cases.append({"name": name, "status": "skipped", "reason": reason})


def finish(status):
    global _active
    if _active is not None:
        _active["status"] = status
        _active = None
    return list(_cases)


def outcome(cases):
    """The initial group label isn't evidence that a test ran."""
    if not any(case["status"] == "skipped" for case in cases):
        return "passed"
    if any(case["status"] == "passed" for case in cases[1:]):
        return "partial"
    return "skipped"
