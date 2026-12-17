"""Portable checks for compiler selection and coverage reporting."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

from checks import report
from checks.commands import defaults_commands
from checks.core import GUIDE, SUITE


class RunnerTest(unittest.TestCase):
    def test_unknown_external_compiler_rejected_before_language_checks(self):
        with tempfile.TemporaryDirectory() as tmp:
            binary = Path(tmp) / "tarsc"
            binary.write_text('#!/bin/sh\ntest "$1" = --version || exit 9\necho local-build\n')
            binary.chmod(0o755)
            env = dict(os.environ, TARSC_DEMO=str(binary), TARS_HANDBOOK_BASELINE="")
            for name in ("node", "typescript", "java", "kotlin"):
                with self.subTest(target=name):
                    proc = subprocess.run(["bash", SUITE / "verify.sh", name], cwd=tmp, env=env,
                                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                                          text=True, timeout=20)
                    self.assertEqual(proc.returncode, 2, proc.stdout)
                    self.assertIn("Unknown compiler baseline", proc.stdout)

    def test_defaults_compiler_precedence(self):
        setup, _, _ = defaults_commands((GUIDE / "defaults.md").read_text())
        with tempfile.TemporaryDirectory(prefix="compiler selection ") as tmp:
            root = Path(tmp)
            env = dict(os.environ, NODE_TEST_ROOT=tmp, PATH=tmp + os.pathsep + os.environ["PATH"])
            for name in ("tarsc", "TARSC_EXECUTABLE", "TARSC_DEMO"):
                binary = root / name
                binary.write_text(f'#!/bin/sh\necho {name} "$@"\n')
                binary.chmod(0o755)
                env.pop(name, None)
            for name in ("tarsc", "TARSC_EXECUTABLE", "TARSC_DEMO"):
                with self.subTest(selected=name):
                    cwd = root / ("project-" + name)
                    cwd.mkdir()
                    if name != "tarsc":
                        env[name] = str(root / name)
                    output = subprocess.check_output(["bash", "-ec", setup], cwd=cwd, env=env,
                                                     text=True, timeout=10)
                    self.assertEqual(output, name + " --node_out=runtime=tars,long_type=string:gen Defaults.tars\n")

    def test_case_reports_are_isolated(self):
        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp) / "report.json"
            report.begin("legacy")
            report.skip("wire", "historical compiler")
            old = report.finish("passed")
            report.begin("node")
            report.step("exchange")
            current = report.finish("failed")
            report.save(output, {"legacy": old, "current": current})
            saved = json.loads(output.read_text())
            self.assertEqual(saved["legacy"][-1],
                             {"name": "wire", "status": "skipped", "reason": "historical compiler"})
            self.assertEqual(saved["current"], [{"name": "node", "status": "passed"},
                                                {"name": "exchange", "status": "failed"}])


if __name__ == "__main__":
    unittest.main()
