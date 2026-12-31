"""Exercise a real package, including offline and concurrent resolution."""
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
import platform
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[2]
ASSETS = Path(sys.argv[1]).resolve()
LOCK = ASSETS / 'tarsc.lock'
SPEC = json.loads(LOCK.read_text())
BASE = {k: v for k, v in os.environ.items() if not k.startswith('TARSC_')}


def run(*args, error=None, **extra):
    proc = subprocess.run([TOOL, *args, '--lock', LOCK],
                          capture_output=True, text=True, env={**BASE, **extra}, timeout=60)
    if error:
        if not proc.returncode or error not in proc.stderr:
            raise RuntimeError((args, proc.returncode, proc.stderr))
    elif proc.returncode:
        raise RuntimeError(proc.stderr)
    return proc.stdout.strip()


def check(tmp):
    BASE.update(TARSC_LANG="en", TARSC_CACHE_DIR=str(tmp/'cache'), TARSC_OFFLINE='1')
    prefix = tmp/'install with spaces'
    local = ('--assets', ASSETS)
    run('resolve', error='offline:')
    run('resolve', TARSC_EXECUTABLE=str(LOCK), error='mismatched')
    mirrored = tmp/'mirror'/('v'+SPEC['version'])
    mirrored.mkdir(parents=True)
    for asset in SPEC['platforms'].values():
        path = ASSETS/asset['file']
        assert hashlib.sha256(path.read_bytes()).hexdigest() == asset['sha256']
        with zipfile.ZipFile(path) as z:
            assert len(z.namelist()) == 1
            assert hashlib.sha256(z.read(z.namelist()[0])).hexdigest() == asset['binary_sha256']
        (mirrored/path.name).write_bytes(b'bad')
    run('resolve', '--assets', mirrored, error='SHA256 mismatch')
    for path in mirrored.iterdir():
        shutil.copyfile(ASSETS/path.name, path)

    def resolve(_):
        return run('resolve', TARSC_OFFLINE='0', TARSC_MIRROR=mirrored.parent.as_uri())
    with ThreadPoolExecutor(4) as pool:
        paths = set(pool.map(resolve, range(4)))
    assert paths == {run('resolve')}
    if 'EXPECTED_HOST' in BASE:
        assert Path(next(iter(paths))).parents[1].name == BASE['EXPECTED_HOST']
    cached = Path(paths.pop())
    cached.write_bytes(b'broken')
    run('resolve', error='offline:')
    run('resolve', *local)
    opts = ('--prefix', prefix)
    exe = Path(run('install', *opts))
    assert run('resolve', PATH=str(exe.parent)+os.pathsep+BASE['PATH']) == str(exe)
    version = subprocess.check_output([exe, '--version']).decode()
    assert SPEC['version'] in version and SPEC['commit'] in version
    out = tmp/'generated files'
    manifest = tmp/'outputs.json'
    subprocess.run([exe, '--cpp_out='+str(out), '--manifest_out='+str(manifest), ROOT/'hello.tars'], check=True)
    assert (out/'hello.h').is_file() and json.loads(manifest.read_text())['files'] == [str(out/'hello.h')]
    # Windows runners check out on D: and generate under C:. Rebuilding
    # across volumes must allow a different hello.tars to replace the output.
    header = (out/'hello.h').read_bytes()
    subprocess.run([exe, '--cpp_out='+str(out), ROOT/'hello.tars'], check=True)
    other = tmp/'hello.tars'
    shutil.copyfile(ROOT/'hello.tars', other)
    assert (out/'hello.h').read_bytes() == header
    subprocess.run([exe, '--cpp_out='+str(out), other], check=True, env=BASE)
    updated = (out/'hello.h').read_bytes().splitlines()
    assert updated[0] != header.splitlines()[0] and updated[1:] == header.splitlines()[1:]
    run('uninstall', *opts)
    assert not exe.exists()
    sdk = Path(run('bundle', *local, '--prefix', tmp / 'package'))
    assert json.loads((sdk / 'tarsc.lock').read_text()) == SPEC
    for name, asset in SPEC['platforms'].items():
        path = sdk / name / ('tarsc.exe' if name.startswith('windows-') else 'tarsc')
        assert hashlib.sha256(path.read_bytes()).hexdigest() == asset['binary_sha256']
    run('bundle', *local, '--prefix', sdk.parent, error='fresh staging')
    names = ['tars2cpp', 'tars2case', 'tars2go', 'tars2py', 'tars2python', 'tars2android', 'tars2c', 'tars2cs', 'tars2oc', 'tars2node']
    args = [arg for name in names for arg in ('--alias', name)]
    aliases = [exe.with_name(name + exe.suffix) for name in names]
    conflict = aliases[names.index('tars2case')]
    conflict.write_bytes(b'unmanaged')
    run('install', *opts, *args, error=conflict.name)
    assert not exe.exists() and not aliases[0].exists() and conflict.read_bytes() == b'unmanaged'
    conflict.unlink()
    run('install', *opts, *args)
    for path in aliases:
        assert path.samefile(exe)
        subprocess.run([path, '--version'], check=True, stdout=subprocess.DEVNULL)
    subprocess.run([aliases[0], '--dir=' + str(tmp/'cpp'), ROOT/'hello.tars'], check=True)
    assert (tmp/'cpp/hello.h').is_file()
    subprocess.run([aliases[names.index('tars2android')], '--dir=' + str(tmp/'android'),
                    ROOT/'test/compat/p6/Sample.tars'], check=True)
    assert sorted(f.name for f in (tmp/'android').rglob('*.java')) == ['Detail.java', 'Msg.java', 'State.java']
    for alias, expected in [('tars2case', 'echo.case'), ('tars2c', 'Sample.c'), ('tars2cs', 'Com/QQ/Demo/Msg.cs'), ('tars2oc', 'DemoMsg.m')]:
        subprocess.run([aliases[names.index(alias)], '--dir=' + str(tmp/alias),
                        ROOT/'test/compat/p6/Sample.tars'], check=True)
        assert (tmp/alias/expected).is_file()
    aliases[-1].unlink()
    shutil.copy2(exe, aliases[-1])
    run('uninstall', *opts, error='modified')
    assert all(path.exists() for path in aliases) and exe.exists()
    aliases[-1].unlink()
    os.link(exe, aliases[-1])
    run('uninstall', *opts)
    assert not exe.exists() and not any(path.exists() for path in aliases)
    exe.write_bytes(b'other install')
    proc = subprocess.run([TOOL, 'install', '--lock', LOCK, *opts],
                          env=BASE, capture_output=True)
    assert proc.returncode and exe.read_bytes() == b'other install'
    print('Distribution checks passed:', cached.name, sys.platform)


with tempfile.TemporaryDirectory() as directory:
    # Native CI receives archives only. Bootstrap from the trusted lock,
    # independently of the cache and PATH under test.
    arch = platform.machine().lower()
    host = os.environ.get('EXPECTED_HOST') or platform.system().lower() + '-' + {
        'x86_64': 'amd64', 'aarch64': 'arm64', 'armv7l': 'armv7'}.get(arch, arch)
    asset = SPEC['platforms'][host]
    archive = ASSETS / asset['file']
    assert hashlib.sha256(archive.read_bytes()).hexdigest() == asset['sha256']
    TOOL = Path(directory) / ('tarsc.exe' if os.name == 'nt' else 'tarsc')
    with zipfile.ZipFile(archive) as z:
        binary = z.read(TOOL.name)
    assert hashlib.sha256(binary).hexdigest() == asset['binary_sha256']
    TOOL.write_bytes(binary)
    TOOL.chmod(0o755)
    check(Path(directory))
    install = Path(directory) / 'standalone'
    for action in ['install', 'uninstall']:
        subprocess.run([TOOL, action, '--prefix', install], check=True, env=BASE)
        assert (install / 'bin' / TOOL.name).exists() == (action == 'install')

    # Run on native Windows ARM64 too. Isolate both the manager and cache.
    home = Path(directory) / 'managed home'
    home.mkdir()
    env = dict(BASE, HOME=str(home), USERPROFILE=str(home), TARSC_CACHE_DIR=str(home/'versions'))
    shared = subprocess.check_output([TOOL, 'share', '--lock', LOCK], env=env, text=True).strip()
    assert Path(shared).read_bytes() == binary
    managed = Path(subprocess.check_output([TOOL, 'install'], env=env, text=True).strip())
    assert managed.read_bytes() == binary
    assert SPEC['version'] in subprocess.check_output([managed, 'list'], env=env, text=True)
    subprocess.run([managed.with_name('tars2cpp' + TOOL.suffix), '--dir=' + str(home),
                    ROOT/'hello.tars'], env=env, check=True)
    assert (home/'hello.h').is_file()
    subprocess.run([managed.with_name('tarsmerge' + TOOL.suffix), '--out=' + str(home/'all.tars'),
                    ROOT/'hello.tars'], env=env, check=True)
    assert (home/'all.tars').read_text().splitlines() == (ROOT/'hello.tars').read_text().splitlines()
    subprocess.run([TOOL, 'uninstall'], env=env, check=True)
    assert not managed.exists() and Path(shared).is_file()
