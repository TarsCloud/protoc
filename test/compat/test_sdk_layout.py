"""Compare the 23 historical SDK layout differences against independent tools."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

from test_go_python import legacy_env

FLAGS = {
    'android': ['--base-package=com.test', '--extends-package=com.test', '--not-force-array',
                '--check-default=true', '--with-charset=UTF8', '--with-charset=GBK',
                '--with-JavaBeanRule', '--with-tars', '--include=.'],
    'cs': ['--base-package=Com.Test', '--with-servant', '--with-tars'],
    'python': [],
    'php': [],
}


def compare(root, tool, args):
    compiler = Path(os.environ['TARSC_EXECUTABLE']).resolve()
    old = Path(os.environ['LEGACY_BIN']).resolve() / tool
    if old.read_bytes() == compiler.read_bytes():
        raise ValueError('Legacy executable must be independent: ' + tool)
    layouts = []
    for name, cmd in [('old', [old]), ('new', [compiler, '--compat=' + tool, '--legacy-sdk'])]:
        out = root / name
        out.mkdir()
        subprocess.run([*cmd, '--dir=' + str(out), *args], cwd=root, env=legacy_env(),
                       check=True, stdout=subprocess.DEVNULL)
        layouts.append({str(p.relative_to(out)) for p in out.rglob('*') if p.is_file()})
        shutil.rmtree(out)
    if not layouts[0] or layouts[0] != layouts[1]:
        raise AssertionError((tool, args, layouts))


if __name__ == '__main__':
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp).resolve()
        for file in ['Sample.tars', 'Codec.tars']:
            shutil.copy(Path(__file__).parent / 'p6' / file, root)
        (root / 'Box.tars').write_text('#include "Sample.tars"\nmodule Extra { struct Box { 0 require Demo::Msg msg; }; };\n')
        for lang, flags in FLAGS.items():
            cases = [['Sample.tars'], ['Sample.tars', 'Box.tars']]
            if lang != 'cs':
                cases.append(['Codec.tars'])
            for args in cases + [[flag, 'Sample.tars'] for flag in flags]:
                compare(root, 'tars2' + lang, args)
            print(lang, len(cases) + len(flags), 'legacy layouts passed')
