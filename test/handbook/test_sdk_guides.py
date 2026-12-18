"""Offline integration checks for a complete Tars workspace with installed SDK locks."""
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import unittest

from checks.core import DOCS, GUIDE, ROOT
from checks.locks import verify_lock


class SDKGuides(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.work = Path(tmp.name)
        self.env = dict(os.environ, GOWORK="off", CARGO_TARGET_DIR=str(self.work / "target"))
        for name in ("TARSC_EXECUTABLE", "TARSC_BIN"):
            self.env.pop(name, None)

    def invoke(self, *args, cwd=None):
        return subprocess.check_output(args, cwd=cwd or self.work, env=self.env, text=True, timeout=300).strip()

    def test_documented_locks(self):
        versions = (GUIDE / "versions.md").read_text()
        entries = re.findall(r"`([^\s`]+/tarsc\.lock)` \| `sh ([^\s`]+/scripts/install-tarsc.sh) --resolve`", versions)
        expected = {"cpp", "java", "rust", "go/tars/tools/tars2go", "nodejs/nodetools-cli",
                    "php/tars2php", "python/tarscpp"}
        self.assertCountEqual([lock for lock, _ in entries], [d + "/tarsc.lock" for d in expected])
        for lock, script in entries:
            with self.subTest(lock=lock):
                self.assertEqual(script, str(Path(lock).parent / "scripts/install-tarsc.sh"))
                binary = Path(self.invoke("sh", script, "--resolve", cwd=ROOT))
                data = json.loads((ROOT / lock).read_text())
                self.assertTrue(binary.is_absolute())
                verify_lock(versions, data, binary.read_bytes(), self.invoke(binary, "--version"))

    def test_cpp_resolver(self):
        cpp = ROOT / "cpp"
        self.assertIn("cmake -P cmake/CheckTarsc.cmake", (DOCS / "dev/tarscpp/tarsc.md").read_text())
        tool = self.invoke("sh", "scripts/install-tarsc.sh", "--resolve", cwd=cpp)
        self.assertIn(tool, self.invoke("cmake", "-P", "cmake/CheckTarsc.cmake", cwd=cpp))

    def test_node_templates(self):
        cli = ROOT / "nodejs/nodetools-cli"
        package = self.work / "node_modules/@tars/nodetools-cli"
        package.parent.mkdir(parents=True)
        package.symlink_to(cli, target_is_directory=True)
        for template, folder, suffix in (("javascript", "protocol", "js"), ("typescript", "src/protocol", "ts")):
            with self.subTest(template=template):
                dest = self.work / folder
                dest.mkdir(parents=True)
                shutil.copy(GUIDE / "Hello.tars", dest)
                source = (cli / "templates" / template / "tars/generate.cjs").read_text()
                (self.work / "generate.cjs").write_text(source.replace("${TARSFILE_NAME}", "Hello"))
                self.invoke("node", "generate.cjs")
                self.assertTrue((dest / ("HelloImp." + suffix)).is_file())

    def test_php_composer(self):
        package = self.work / "tars2php"
        shutil.copytree(ROOT / "php/tars2php", package, ignore=shutil.ignore_patterns(".git", "vendor", "client", "server"))
        php = os.getenv("TARS_COMPOSER_PHP") or "php"
        for name, config in (("client", "tarsclient.proto.php"), ("server", "tars.proto.php")):
            with self.subTest(name=name):
                self.invoke(php, "../src/tars2php.php", config, cwd=package / "tests")
                files = list((package / "tests" / name).rglob("*.php"))
                self.assertTrue(files)
                for file in files:
                    self.invoke(php, "-l", str(file.relative_to(package / "tests")), cwd=package / "tests")

    def test_rust_interop(self):
        page = (DOCS / "dev/tarsrust/tarsc.md").read_text()
        sdk = ROOT / "rust"
        self.assertIn("cargo build --locked -p tars-interop", page)
        self.assertIn('-o "rust:$out" -I examples/interop/idl examples/interop/idl/interop.tars', page)
        binary = self.invoke("sh", "scripts/install-tarsc.sh", "--resolve", cwd=sdk)
        self.invoke(binary, "-o", "rust:" + str(self.work), "-I", "examples/interop/idl",
                    "examples/interop/idl/interop.tars", cwd=sdk)
        self.assertIn("pub mod interop_app", (self.work / "interop.rs").read_text())
        self.invoke("cargo", "build", "--locked", "--offline", "-p", "tars-interop", cwd=sdk)
        modules, = (self.work / "target/debug/build").glob("tars-interop-*/out/generated_modules.inc")
        self.assertIn("pub mod interop;", modules.read_text())

    def test_go_launcher(self):
        tool = self.work / "tars2go"
        self.invoke("go", "build", "-o", tool, ".", cwd=ROOT / "go/tars/tools/tars2go")
        demo = self.work / "demo"
        shutil.copytree(ROOT / "go/examples/Tars2Go", demo, ignore=shutil.ignore_patterns("tars-protocol"))
        args = ["-include=base", "-outdir=tars-protocol", "-module", "demo", "demo.tars"]
        self.assertIn("tars2go " + " ".join(args), (DOCS / "dev/tarsgo/tarsc.md").read_text())
        self.invoke(tool, *args, cwd=demo)
        self.assertTrue(list((demo / "tars-protocol").rglob("*.go")))
        sdk = ROOT / "go"
        # Only compile the generated IDL packages, without the unrelated protobuf demo dependencies.
        (demo / "go.mod").write_text("module demo\n\ngo 1.21\n")
        self.invoke("go", "mod", "edit", "-replace=github.com/TarsCloud/TarsGo=" + str(sdk), cwd=demo)
        self.invoke("go", "build", "-mod=mod", "./tars-protocol/...", cwd=demo)
        echo = self.work / "examples/EchoTestServer"
        shutil.copytree(sdk / "examples/EchoTestServer", echo, ignore=shutil.ignore_patterns("tars-protocol"))
        (self.work / "hack").symlink_to(sdk / "hack", target_is_directory=True)
        self.env.update(GOBIN=str(self.work), TARSC_OFFLINE="1")
        self.invoke("make", "TARSBUILD", cwd=echo)
        self.assertTrue(list((echo / "tars-protocol").rglob("*.go")))
        self.invoke("go", "mod", "edit", "-replace=github.com/TarsCloud/TarsGo=" + str(sdk), cwd=echo)
        self.invoke("go", "build", "-mod=mod", "./...", cwd=echo)

    def test_python_wheel(self):
        python = Path(shutil.which(os.environ.get("TARSPYTHON_BIN") or "python3"))
        scripts = Path(self.invoke(python, "-c", "from pathlib import Path; import tars.compiler; "
                                   "print(Path(tars.compiler.__file__).parent / 'scripts')"))
        self.invoke("sh", scripts / "install-tarsc.sh", "--resolve")
        shutil.copy(ROOT / "python/example/HelloServer/Hello.tars", self.work)
        self.assertIn("tars2py --dir=Test Hello.tars", (DOCS / "hello-world/tarspython.md").read_text())
        self.invoke(python.with_name("tars2py"), "--dir=Test", "Hello.tars")
        self.invoke(python, "-c", "from Test.Hello import HelloProxy, Hello, TestReq; print(TestReq())")


if __name__ == "__main__":
    unittest.main()
