"""Portable checks for compiler selection and coverage reporting."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from checks import report
from checks.catalog import check_links, check_rust
from checks.commands import defaults_commands
from checks.core import GUIDE, SUITE
from checks.locks import verify_lock


class RunnerTest(unittest.TestCase):
    @patch("platform.system", return_value="Darwin")
    @patch("platform.machine", return_value="arm64")
    def test_lock_mutations(self, machine, system):
        data = {"version": "1.2.3", "commit": "a" * 40, "platforms": {
            "darwin-arm64": {"binary_sha256": hashlib.sha256(b"local").hexdigest()},
            "linux-arm64": {"binary_sha256": hashlib.sha256(b"other").hexdigest()}}}
        text = "均锁定 `1.2.3`，其编译器提交为 `aaaaaaa`"
        info = "版本: 1.2.3\n构建: (" + data["commit"] + ")"
        verify_lock(text, data, b"local", info)
        verify_lock(text, data, b"local", info.replace("版本", "Version").replace("构建", "Build"))
        for doc, binary, version in ((text.replace("1.2.3", "9.9.9"), b"local", info),
                                     (text.replace("aaaaaaa", "deadbee"), b"local", info),
                                     (text, b"other", info), (text, b"bad", info),
                                     (text, b"local", info.replace("1.2.3", "1.2.34")),
                                     (text, b"local", info.replace("a", "b"))):
            with self.subTest(doc=doc, binary=binary, version=version), self.assertRaises(RuntimeError):
                verify_lock(doc, data, binary, version)

    def test_catalog_checks_only_local_links_outside_examples(self):
        with tempfile.TemporaryDirectory() as tmp:
            page = Path(tmp) / "README.md"
            page.write_text("[current](README.md#here) [site](https://example.org)\n"
                            "```md\n[example](missing.md)\n```\n")
            check_links(page)
            page.write_text(page.read_text() + "[broken](missing.md)")
            with self.assertRaisesRegex(RuntimeError, "missing local file"):
                check_links(page)

    def test_rust_status_and_compiler_lookup(self):
        with tempfile.TemporaryDirectory() as tmp:
            page = Path(tmp) / "tarsrust" / "faq.md"
            page.parent.mkdir()
            page.write_text("sh scripts/install-tarsc.sh --resolve")
            check_rust(page)
            for text, reason in (("仅供实验", "stale Rust status"),
                                 ("TarsRust（实验性）", "stale Rust status"),
                                 ("回退到通过 Go 运行编译器", "incorrect Rust resolver")):
                with self.subTest(text=text), self.assertRaisesRegex(RuntimeError, reason):
                    page.write_text(text)
                    check_rust(page)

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

    def test_coverage_classification(self):
        report.begin("empty")
        report.skip("unsupported", "old runtime")
        self.assertEqual(report.outcome(report.finish("passed")), "skipped")
        report.step("supported")
        self.assertEqual(report.outcome(report.finish("passed")), "partial")
        report.begin("full")
        self.assertEqual(report.outcome(report.finish("passed")), "passed")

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
