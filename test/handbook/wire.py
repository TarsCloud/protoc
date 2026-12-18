"""Encode real Hello.User values in Go and require byte-for-byte re-encoding."""
from pathlib import Path
import shutil
import tempfile

from checks.commands import blocks
from checks.core import GUIDE, ROOT, SUITE, compiler_path, execute, go_env, require


def exchange(root):
    fixture = SUITE / "fixtures/wire"
    env = go_env(root)
    execute(["dotnet", "new", "console", "--framework", "net8.0", "--no-restore", "-o", "cs"], root, env)
    execute([compiler_path(), "--go_out=gen/go", "--c_out=c", "--csharp_out=cs/Generated",
             "--swift_out=codec_only:Sources/Probe", GUIDE / "Hello.tars"], root, env)
    shutil.copy(fixture / "encode.go.in", root / "encode.go")
    execute(["go", "run", "-mod=mod", "encode.go"], root, env)
    files = sorted(f.name for f in root.glob("*.bin"))
    require(len(files) == 13 and (root / "-1.bin").read_bytes().hex() == "00ff160454617273",
            "Missing signed Go fixtures")
    runtime = ROOT / "tup/tup-c"
    for mode in ("-fsigned-char", "-funsigned-char"):
        execute(["clang", mode, "-Ic", "-I" + str(runtime), fixture / "decode.c", "c/Hello.c",
                 runtime / "Tars_c.c", "-o", "decode"], root, env)
        execute(["./decode", *files], root, env, "PASS C")
    package, _ = blocks("../tarsios/swift.md", "swift")
    (root / "Package.swift").write_text(package)
    shutil.copy(fixture / "main.swift", root / "Sources/Probe")
    execute(["swift", "run", "Probe", *files], root, env, "PASS Swift")
    shutil.copy(fixture / "Program.cs", root / "cs")
    execute(["dotnet", "run", "--project", "cs", "--", *files], root, env, "PASS C#")
    print("PASS signed wire")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        exchange(Path(tmp))
