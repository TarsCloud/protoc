"""Test offline Java/Rust release trees without legacy sources or user overrides."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

from test_go_python import root


def check(cwd, *cmd, expect_error=False):
    print(cwd.name, *cmd, flush=True)
    proc = subprocess.run(cmd, cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                          text=True, timeout=600)
    if expect_error:
        if proc.returncode and 'SHA256 mismatch' in proc.stdout:
            return
    elif not proc.returncode:
        return proc.stdout
    raise RuntimeError(proc.stdout[-4000:])


def test(work, assets, language=None):
    for key in ['TARSC_EXECUTABLE', 'TARSC_BIN']:
        os.environ.pop(key, None)
    os.environ['TARSC_OFFLINE'] = '1'
    os.environ['TARSC_CACHE_DIR'] = str(work / 'shared cache')
    languages = [language] if language else ['java', 'rust']
    for name in languages:
        dest = work / name
        # Skip only the retired generator roots, never runtime protocol sources.
        def ignore(path, files):
            excluded = {'.git', '.gradle', 'target', 'build', 'tarsc-sdk'}
            if Path(path) in [root / 'java/tools', root / 'rust']:
                excluded.update(['protoc', 'tarsc-bin'])
            return excluded
        shutil.copytree(root / name, dest, ignore=ignore)
        shutil.copyfile(assets / 'tarsc.lock', dest / 'tarsc.lock')
        if name == languages[0]:
            if os.name == 'nt':
                check(dest, 'powershell.exe', '-NoProfile', '-File', 'scripts/install-tarsc.ps1', '-Assets', assets)
            else:
                check(dest, 'sh', 'scripts/install-tarsc.sh', '--assets', assets)
        if name == 'java':
            gradle = ['./gradlew', '--offline']
            if os.getenv('TEST_GRADLE_INIT'):
                gradle.extend(['-I', os.environ['TEST_GRADLE_INIT']])
            log = check(dest, *gradle, ':interop:compileJava', ':interop:checkKotlinRpc')
            assert 'KOTLIN_RPC_OK' in log
            repeat = [*gradle, ':interop:generateTarsJava']
            assert 'generateTarsJava UP-TO-DATE' in check(dest, *repeat)
        else:
            repeat = ['cargo', 'build', '--offline', '--locked', '-p', 'tars-interop', '-v']
            check(dest, *repeat)
            assert 'Fresh tars-interop' in check(dest, *repeat)
        # A valid executable with the wrong digest must never be run.
        os.environ['TARSC_EXECUTABLE'] = sys.executable
        check(dest, *repeat, expect_error=True)
        del os.environ['TARSC_EXECUTABLE']
        check(dest, *repeat)
        print(name, 'offline default, incremental build and mismatch rejection passed', flush=True)


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('assets', type=Path)
    parser.add_argument("--language", choices=["java", "rust"])
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix='Tars SDK ') as tmp:
        test(Path(tmp), args.assets.resolve(), args.language)
