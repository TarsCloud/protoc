"""Replay the migration corpus without writing generated files into runtime repos."""
import argparse
import difflib
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import subprocess
import tempfile

import reference

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def tree(folder):
    return {str(p.relative_to(folder)): sha(p) for p in sorted(folder.rglob('*')) if p.is_file()}


def run(work, out, args, report):
    result = subprocess.run(list(map(str, args)), cwd=work, capture_output=True, text=True)
    report['commands'].append(dict(cwd=str(work), argv=list(map(str, args)),
                                   exit=result.returncode, output=str(out)))
    if result.returncode:
        raise SystemExit(f"{args[0]} failed: {result.stdout}\n{result.stderr}")


def replay(work, temp, candidate, cpp_tool, report):
    protocol = work / 'cpp/servant/protocol'
    corpus = {name: reference.extract(work, temp, name, path)
              for name, path in reference.CORPUS.items()}
    java = corpus['java']
    cases = {
        'java': (sorted(java.glob('*.tars')), 9, 58, True),
        'rust': ([corpus['rust'] / 'interop.tars'], 1, 1, True),
        'cpp': (sorted(protocol.glob('*/*.tars')), 22, 22, None),
    }
    if not candidate:
        candidate = temp / 'tarsc'
        run(ROOT, candidate, ['go', 'build', '-o', candidate, './cmd/tarsc'], report)
    report['tools']['tarsc'] = sha(candidate)
    failed = []
    for lang, (inputs, count, expected, source) in cases.items():
        if len(inputs) != count:
            raise SystemExit(f'{lang}: expected {count} IDLs, got {len(inputs)}')
        base = temp / 'reference' if source else work
        report['inputs'].update({str(p.relative_to(base)): sha(p) for p in inputs})
        old = reference.build(work, temp, lang) if source else cpp_tool
        if old.samefile(candidate) or sha(old) == sha(candidate):
            raise SystemExit(f'{lang}: candidate cannot be its own reference')
        if not old.is_file():
            raise SystemExit(f'Build the reference tool first: {old}')
        report['tools'][lang] = sha(old)
        ref, new = temp / lang / 'reference', temp / lang / 'candidate'
        for dest in (ref, new):
            dest.mkdir(parents=True)
        if lang == 'cpp':
            includes = ';'.join(str(protocol / part) for part in ('servant', 'framework', 'tup'))
            for idl in inputs:
                run(work, ref, [old, '--with-tars', '--include=' + includes, '--dir=' + str(ref), idl], report)
                run(work, new, [candidate, '-I', includes, '-o', f'cpp:{new}', idl], report)
        else:
            for tool, dest in ((old, ref), (candidate, new)):
                flags = ['-I', java] if lang == 'java' else []
                run(work, dest, [tool, *flags, '-o', f'{lang}:{dest}', *inputs], report)
        before, after = tree(ref), tree(new)
        changes = sorted(k for k in before.keys() | after.keys() if before.get(k) != after.get(k))
        report['outputs'][lang] = dict(reference=before, candidate=after, differences=changes)
        print(f'{lang}: {len(inputs)} IDLs, {len(before)} reference, {len(after)} candidate, {len(changes)} changed')
        if len(before) != expected or before.keys() != after.keys():
            failed.append(lang)
        # Pin complete bytes, including ownership headers, Java optional fields,
        # Rust typed push callbacks and zero-valued enum defaults.
        pins = {'java': 'java-optional-sha256.json', 'rust': 'rust-push-sha256.json'}
        if lang in pins:
            reviewed = json.loads((HERE / pins[lang]).read_text())
            actual = {name: dict(reference=before.get(name), candidate=after.get(name))
                      for name in changes}
            if actual != reviewed:
                failed.append(f'{lang} reviewed output baselines')
        if lang == 'cpp':
            # Keep complete diffs for review. A passing file-list check does not imply ABI parity.
            with (HERE / '.logs/cpp.diff').open('w') as diff:
                for name in changes:
                    a, b = ref / name, new / name
                    diff.writelines(difflib.unified_diff(
                        a.read_text().splitlines(True) if a.exists() else [],
                        b.read_text().splitlines(True) if b.exists() else [],
                        'legacy/' + name, 'candidate/' + name))
            symbols = []
            for folder in (ref, new):
                decls = {name: re.findall(r'^\s*((?:struct|class|enum|virtual)\s+[^\n{]+)',
                                           (folder / name).read_text(), re.M) for name in tree(folder)}
                (HERE / f'.logs/{folder.name}-cpp-api.json').write_text(json.dumps(decls, indent=2))
                symbols.append({
                    name: {line.split()[1].split(':')[0] for line in lines
                           if line.startswith(('class ', 'struct ', 'enum '))}
                    for name, lines in decls.items()
                })
            legacy, generated = symbols
            missing = {k: sorted(v - generated.get(k, set())) for k, v in legacy.items()
                       if v - generated.get(k, set())}
            report['cpp_missing_declarations'] = missing
            allowed = json.loads((HERE / 'cpp-known-gaps.json').read_text())
            for header, names in missing.items():
                unexpected = sorted(set(names) - set(allowed.get(header, [])))
                if unexpected:
                    failed.append(f'{header}: lost {unexpected}')
            print(f'cpp: {sum(map(len, missing.values()))} missing declaration names across '
                  f'{len(missing)} headers. Check cpp.diff before switching tools.')
    if failed:
        raise SystemExit('Unexpected output differences: ' + ', '.join(failed))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--workspace', type=Path, default=ROOT.parent)
    parser.add_argument('--compiler', type=Path, help='Prebuilt tarsc, otherwise build from source')
    parser.add_argument('--cpp-tool', type=Path, help='Pinned legacy tars2cpp built out of tree')
    args = parser.parse_args()
    work = args.workspace.resolve()
    cpp_tool = args.cpp_tool.resolve() if args.cpp_tool else work / 'cpp/build/bin/tars2cpp'
    os.environ['GOWORK'] = 'off'
    logs = HERE / '.logs'
    logs.mkdir(exist_ok=True)
    report = dict(platform=platform.platform(), inputs={}, tools={}, outputs={}, commands=[],
                  expected_revisions=(HERE / 'runtimes.lock').read_text().splitlines(), passed=False)
    report['revisions'] = {}
    if (ROOT / '.git').exists():
        report['revisions']['protoc'] = subprocess.check_output(
            ['git', 'rev-parse', 'HEAD'], cwd=ROOT, text=True).strip()
    try:
        for item in report['expected_revisions']:
            path, _, expected = item.split()
            if path in reference.SOURCES:
                report['revisions'][path] = expected
                continue
            repo = work / path
            if (repo / '.git').exists():
                actual = subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=repo, text=True).strip()
                if actual != expected:
                    raise SystemExit(f'{path}: expected {expected}, got {actual}')
                report['revisions'][path] = actual
            else:
                report['revisions'][path] = 'source archive (revision unverified)'
        with tempfile.TemporaryDirectory() as tmp:
            replay(work, Path(tmp), args.compiler.resolve() if args.compiler else None, cpp_tool, report)
        report['passed'] = True
    finally:
        (logs / 'baseline.json').write_text(json.dumps(report, indent=2) + '\n')


if __name__ == '__main__':
    main()
