#!/usr/bin/env bash
# Check the SDK lock and the standalone Maven build without writing into either checkout.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=${TARS_ROOT:-"$here/../../.."}
docs=${TARS_DOCS_DIR:-"$root/docs"}
guide=$(cd "$docs/dev/tarsc" && pwd)
installer=$(cd "$root/java/scripts" && pwd)/install-tarsc.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
unset TARSC_EXECUTABLE TARSC_BIN
printf '#!/bin/sh\nexit 1\n' > wrong-compiler
chmod +x wrong-compiler
if TARSC_EXECUTABLE="$PWD/wrong-compiler" sh "$installer" --resolve > resolve.log 2>&1; then
    echo 'Expected the SDK to reject the wrong compiler' >&2
    exit 1
fi
grep -q 'SHA256 mismatch' resolve.log || { cat resolve.log >&2; exit 1; }
compiler=$(sh "$installer" --resolve)
"$compiler" --version
cp "$guide/demo/maven/pom.xml" "$guide/Hello.tars" .
python3 - "$guide/java.md" "$compiler" "$@" <<'PY'
from pathlib import Path
import re
import shlex
import subprocess
import sys

commands, = re.findall(r"```sh\n(mvn clean\n[^\n]+\nmvn compile)\n```", Path(sys.argv[1]).read_text())
for line in commands.splitlines():
    tool, *args = shlex.split(line)
    prefix = {"mvn": ["mvn", "-B", *sys.argv[3:]], "tarsc": [sys.argv[2]]}[tool]
    subprocess.run(prefix + args, check=True)
PY
for name in User HelloPrx HelloPrxCallback HelloPrxProxy HelloServant HelloServantDispatcher; do
    test -s "target/classes/testapp/$name.class" || { echo "Missing $name.class" >&2; exit 1; }
done
echo 'PASS Java SDK lock and Maven'
