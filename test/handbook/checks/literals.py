"""Compile and run the developer guide's Defaults.tars in an isolated project."""
import os
from pathlib import Path
import shutil
import shlex
import tempfile

from checks.commands import blocks, defaults_commands, snippet
from checks.core import (DEMO, GUIDE, ROOT, SUITE, compiler_path, cpp_includes, execute,
                         go_env, java_cp, javac_path)

FIXTURES = SUITE / "fixtures"


def literals(lang, cwd):
    cwd.mkdir()
    flags = {"swift": "models_only:", "objc": "models_only:",
             "typescript": "runtime=tars,long_type=string:"}
    inputs = [GUIDE / "Defaults.tars", FIXTURES / "Boundaries.tars"]
    if lang in ("java", "kotlin", "android"):
        inputs.extend(GUIDE / "idl/modules" / name for name in ("Common.tars", "Orders.tars", "Policy.tars"))
    if lang in ("go", "java"):
        inputs.append(FIXTURES / "Numeric.tars")
    if lang in ("cpp", "swift"):
        inputs.append(FIXTURES / "Aliases.tars")
    if lang == "kotlin":
        inputs.append(FIXTURES / "Minimum.tars")
    if lang in ("go", "php"):
        inputs.append(FIXTURES / "Quotes.tars")
    if lang != "node":
        execute([compiler_path(), f"--{lang}_out={flags.get(lang, '')}gen", *inputs], cwd)
    if lang == "go":
        env = go_env(cwd)
        for probe in ("defaults.go", "numeric.go"):
            shutil.copy(FIXTURES / (probe + ".in"), cwd / probe)
            execute(["go", "run", "-mod=mod", probe], cwd, env)
    elif lang == "csharp":
        execute([compiler_path(), "--go_out=gen", "--csharp_out=gen", FIXTURES / "Containers.tars"], cwd)
        shutil.copy(FIXTURES / "Containers.cs.in", cwd / "Check.cs")
        shutil.copy(FIXTURES / "containers.go.in", cwd / "main.go")
        compiler = ["mono", os.environ["CSC_EXE"]] if os.getenv("CSC_EXE") else ["csc"]
        execute([*compiler, "-nologo", "-out:probe.exe", *cwd.glob("gen/*/*.cs"), "Check.cs"], cwd)
        execute(["mono", "probe.exe", "write"], cwd)
        execute(["go", "run", "-mod=mod", "main.go"], cwd, go_env(cwd))
        execute(["mono", "probe.exe", "read"], cwd)
        shutil.copytree(GUIDE / "idl", cwd / "idl")
        cs, = [b for b in blocks("multi-file.md", "sh") if "--csharp_out=gen/query/" in b]
        execute([compiler_path(), *shlex.split(cs)[1:]], cwd)
        shared = FIXTURES / "shared"
        execute([compiler_path(), "--csharp_out=shared", shared / "State.tars", shared / "Job.tars"], cwd)
        check = (shared / "Check.cs.in").read_text().replace("@LOCAL_ENUM@", snippet("others.md", "cs-enum"))
        (cwd / "SharedCheck.cs").write_text(check)
        execute([*compiler, "-nologo", "-out:shared.exe", *cwd.glob("shared/*/*.cs"),
                 *cwd.glob("gen/query/cs/*/*.cs"), "SharedCheck.cs"], cwd)
        execute(["mono", "shared.exe"], cwd)
    elif lang in ("node", "typescript"):
        if lang == "node":
            setup, filename, command = defaults_commands((GUIDE / "defaults.md").read_text())
            shutil.copy(GUIDE / "Defaults.tars", cwd)
            # Simulate a conflicting installation. No previous generation may mask a failed command.
            shadow = cwd / "tarsc"
            shadow.write_text("#!/bin/sh\nexit 73\n")
            shadow.chmod(0o755)
            env = dict(os.environ, TARSC_DEMO=compiler_path(), PATH=str(cwd) + os.pathsep + os.environ["PATH"])
            execute(["bash", "-ec", setup], cwd, env)
            (cwd / filename).write_text(blocks("defaults.md", "js")[0])
            execute(["bash", "-ec", 'exec "$@" >stdout', "run", *command], cwd, env)
            if (cwd / "stdout").read_text() != blocks("defaults.md", "text")[0]:
                raise RuntimeError("Incorrect defaults stdout: " + (cwd / "stdout").read_text())
            execute([compiler_path(), "--node_out=runtime=tars:gen", FIXTURES / "Boundaries.tars"], cwd)
        else:
            (cwd / "node_modules").symlink_to(Path(os.environ["NODE_TEST_ROOT"]).resolve() / "node_modules")
            execute(["node", "node_modules/typescript/bin/tsc", "--strict", "--skipLibCheck",
                     "--target", "ES2020", "--module", "commonjs", "--types", "node",
                     "gen/DefaultsTars.ts", "gen/BoundariesTars.ts"], cwd)
        execute(["node", "-e", r"""
const {Sample} = require("./gen/DefaultsTars"), S = require("@tars/stream");
const assert = require("node:assert/strict");
const job = new (require("./gen/BoundariesTars").Edge.Job)();
assert.deepEqual([job.id, job.count, job.status, job.nextState, job.initial], [8, 8, 20, 20, 10]);
const Job = require("./gen/BoundariesTars").Edge.Job;
for (const [bytes, expected] of [[[0,7],20], [[0,7,0x1c],0], [[0,7,0x10,77],77]]) {
    const value = Job.create(new S.TarsInputStream(new S.BinBuffer(Buffer.from(bytes))));
    assert.deepEqual([value.id, value.status, value.implicitState], [7, expected, 10]);
}
const a = new Sample.Settings();
assert.equal(Sample.BIG, "9007199254740993");
assert.equal(Sample.COPY, Sample.BIG);
for (const limit of [20, 0]) {
    a.limit = limit;
    const b = Sample.Settings.create(new S.TarsInputStream(a.toBinBuffer()));
    assert.deepEqual(b.toObject(), {id: Sample.BIG, flag:"42", label:'你好\n"Tars"\\demo\t!',
        limit, enabled:true, rate:1.25, cost:2.5, note:""});
}
"""], cwd)
    elif lang == "python":
        execute([os.getenv("TARSPYTHON_BIN", "python3"), "-c", r"""
from Edge.Boundaries import Job
job = Job()
if (job.id, job.count, job.status, job.nextState, job.initial) != (8, 8, 20, 20, 10):
    raise ValueError("Python enum defaults")
for data, expected in [([0,7],20), ([0,7,0x1c],0), ([0,7,0x10,77],77)]:
    job = Job()
    job.fromBuffer(bytes(data))
    if (job.id, job.status, job.implicitState) != (7, expected, 0):
        raise ValueError("Python missing or explicit enum")
from Sample.Defaults import Settings
a = Settings()
for limit in (20, 0):
    a.limit = limit
    b = Settings()
    b.fromBuffer(a.toBuffer())
    if (b.id, b.flag, b.label, b.limit, b.enabled, b.rate, b.cost, b.note) != (
            9007199254740993, 42, '你好\n"Tars"\\demo\t!', limit, True, 1.25, 2.5, ''):
        raise ValueError("Python defaults")
"""], cwd, dict(os.environ, PYTHONPATH="gen"))
    elif lang == "php":
        php = os.getenv("TARSPHP_BIN", "php")
        execute(["bash", "-ec", 'exec "$@" >packets', "run", php, "-r", r"""
require 'gen/Edge/Boundaries.php';
$job = new \Edge\Job();
if ([$job->id, $job->count, $job->status, $job->nextState, $job->initial] !== [8, 8, 20, 20, 10]) exit(5);
require 'gen/Quotes/Quotes.php';
$m = new \Quotes\Message();
$buf = TUPAPI::putStruct("1", $m, 1);
if (bin2hex($buf) !== '1a06062254617273220b') exit(2);
foreach (['"hello"', ''] as $title) {
    $m->title = $title;
    $packet = TUPAPI::putStruct("1", $m, 1);
    echo bin2hex($packet), PHP_EOL;
    $copy = TUPAPI::getStruct("1", new \Quotes\Message(), $packet, true, 1);
    if ($copy !== ['name'=>'"Tars"', 'title'=>$title, 'left'=>'"left', 'right'=>'right"', 'single'=>'"', 'slash'=>'\\"']) exit(3);
}
require 'gen/Sample/Defaults.php';
$a = new \Sample\Settings();
if ($a->id !== 9007199254740993 || $a->flag !== 42 || $a->label !== "你好\n\"Tars\"\\demo\t!"
    || $a->limit !== 20 || !$a->enabled || $a->rate !== 1.25 || $a->cost !== 2.5 || $a->note !== '') exit(1);
"""], cwd)
        default, empty = (cwd / "packets").read_text().splitlines()
        (cwd / "php-default").write_bytes(bytes.fromhex(default))
        (cwd / "php-empty").write_bytes(bytes.fromhex(empty))
        execute([compiler_path(), "--go_out=gen", FIXTURES / "Quotes.tars"], cwd)
        shutil.copy(FIXTURES / "quotes.go.in", cwd / "main.go")
        execute(["go", "run", "-mod=mod", "main.go"], cwd, go_env(cwd))
        execute([php, "-r", r"""
require 'gen/Quotes/Quotes.php';
foreach (['default'=>'"hello"', 'empty'=>''] as $suffix=>$title) {
    $copy = TUPAPI::getStruct("1", new \Quotes\Message(), file_get_contents("go-".$suffix), true, 1);
    if ($copy['name'] !== '"Go"' || $copy['title'] !== $title) exit(4);
}
"""], cwd)
    elif lang in ("java", "android", "kotlin"):
        jvm(lang, cwd)
    elif lang == "rust":
        (cwd / "sdk").symlink_to(Path(os.getenv("TARSRUST_DIR", ROOT / "rust")).resolve())
        (cwd / "Cargo.toml").write_text((DEMO / "Cargo.toml.in").read_text().replace("@RUST@", "sdk"))
        (cwd / "src").mkdir()
        (cwd / "src/main.rs").write_text(r"""
#[path="../gen/Defaults.rs"] mod generated;
#[path="../gen/Boundaries.rs"] mod boundaries;
use generated::sample::Settings;
use tars_core::codec::{Buffer, Reader, TarsStruct};
fn main() {
    let job = boundaries::edge::Job::default();
    assert_eq!((job.id, job.count, job.status.0, job.next_state.0, job.initial.0), (8,8,20,20,10));
    for (data, expected) in [(vec![0u8,7],20), (vec![0,7,0x1c],0), (vec![0,7,0x10,77],77)] {
        let value = boundaries::edge::Job::read_from(&mut Reader::new(&data)).unwrap();
        assert_eq!((value.id,value.status.0,value.implicit_state.0), (7,expected,0));
    }
    let a = Settings::default();
    assert_eq!((a.id,a.flag,a.label.as_str(),a.limit,a.enabled,a.rate,a.cost,a.note.as_str()),
        (9007199254740993,42,"你好\n\"Tars\"\\demo\t!",20,true,1.25,2.5,""));
    let mut buf = Buffer::new();
    a.write_to(&mut buf).unwrap();
    assert_eq!(a, Settings::read_from(&mut Reader::new(&buf.to_bytes())).unwrap());
}
""")
        execute(["cargo", "run", "--quiet"], cwd)
    else:
        native(lang, cwd)


def jvm(lang, cwd):
    if lang in ("java", "kotlin"):
        with tempfile.TemporaryDirectory() as tmp:
            store_constants(lang, Path(tmp), java_cp())
    cp = java_cp()
    if lang == "kotlin":
        (cwd / "DefaultsProbe.kt").write_text(r"""
import com.qq.tars.protocol.tars.*
fun main() {
    val pair = orders.Pair()
    pair.external = common.User()
    pair.local = orders.User()
    check(pair.current == 20 && pair.other == 21)
    check(policy.PolicyConsts.LOCAL == 20 && policy.PolicyConsts.EXTERNAL == 21)
    val item = limits.Item()
    check(item.id == Long.MIN_VALUE && item.low == limits.LimitsConsts.MINIMUM)
    val out = TarsOutputStream()
    item.writeTo(out)
    val copy = limits.Item()
    copy.readFrom(TarsInputStream(out.toByteArray()))
    check(copy == item)
    val job = edge.Job()
    check(job.id == 8 && job.count == 8 && job.status == 20 && job.nextState == 20 && job.initial == 10)
    job.readFrom(TarsInputStream(byteArrayOf(0, 7)))
    check(job.id == 7 && job.status == 20 && job.implicitState == 0)
    val a = sample.Settings()
    val stream = TarsOutputStream()
    a.writeTo(stream)
    val b = sample.Settings()
    b.readFrom(TarsInputStream(stream.toByteArray()))
    check(b == a && b.id == 9007199254740993L && b.flag == 42L && b.label == "你好\n\"Tars\"\\demo\t!" &&
          b.enabled && b.limit == 20 && b.rate == 1.25f && b.cost == 2.5 && b.note == "")
}
""")
        execute([os.getenv("KOTLINC", "kotlinc"), "-cp", cp, "-d", "classes", "DefaultsProbe.kt",
                 *cwd.glob("gen/*/*.kt")], cwd)
        main = "DefaultsProbeKt"
    else:
        model, streams = "sample", "com.qq.tars.protocol.tars"
        if lang == "android":
            model, streams = "prx.Sample", "com.tars.tup.tars"
            cp = os.getenv("TARS_ANDROID_CP", os.pathsep.join(
                str(ROOT / f"java/{name}/build/libs/{name}-2.0.0.jar") for name in ("tars-android", "tars-codec")))
        job_class = "prx.Edge.Job" if lang == "android" else "edge.Job"
        orders, common, local, external = (
            ("prx.Orders", "prx.Common", "prx.Policy.cnst.LOCAL.value", "prx.Policy.cnst.EXTERNAL.value")
            if lang == "android" else ("orders", "common", "policy.PolicyConst.LOCAL", "policy.PolicyConst.EXTERNAL"))
        enum_check = f"""
        {orders}.Pair pair = new {orders}.Pair();
        pair.local = new {orders}.User();
        pair.external = new {common}.User();
        if (pair.current != 20 || pair.other != 21 || {local} != 20 || {external} != 21)
            throw new AssertionError("cross-module enum");
        {job_class} job = new {job_class}();
        if (job.id != 8 || job.count != 8 || job.status != 20 || job.nextState != 20 || job.initial != 10)
            throw new AssertionError("Job");
        job.readFrom(new TarsInputStream(new byte[]{{0,7}}));
        if (job.id != 7 || job.status != 20 || job.implicitState != 0)
            throw new AssertionError("missing enum");
        """
        if lang == "java":
            enum_check += """
        TarsOutputStream numbers = new TarsOutputStream();
        new numeric.Values().writeTo(numbers);
        numeric.Values values = new numeric.Values();
        values.readFrom(new TarsInputStream(numbers.toByteArray()));
        if (values.largest != Float.MAX_VALUE || values.smallest != Float.MIN_VALUE ||
            values.big != Double.MAX_VALUE || values.tiny != Double.MIN_VALUE ||
            values.n != 42 || values.low != Integer.MIN_VALUE || values.high != Integer.MAX_VALUE)
            throw new AssertionError("numeric boundaries");
        """
        (cwd / "DefaultsProbe.java").write_text(f"import {model}.Settings; import {streams}.*;" + r"""
class DefaultsProbe {
    public static void main(String[] args) {
""" + enum_check + r"""
        TarsOutputStream output = new TarsOutputStream();
        new Settings().writeTo(output);
        Settings b = new Settings();
        b.readFrom(new TarsInputStream(output.toByteArray()));
        if (b.id != 9007199254740993L || b.flag != 42 || !b.label.equals("你好\n\"Tars\"\\demo\t!") ||
            !b.enabled || b.limit != 20 || b.rate != 1.25f || b.cost != 2.5 || !b.note.isEmpty())
            throw new AssertionError();
    }
}
""")
        execute([javac_path(), "-proc:none", "-cp", cp, "-d", "classes", *cwd.rglob("*.java")], cwd)
        main = "DefaultsProbe"
    execute([Path(javac_path()).with_name("java"), "-cp", "classes" + os.pathsep + cp, main], cwd)


def native(lang, cwd):
    if lang == "swift":
        (cwd / "main.swift").write_text(r"""
import Foundation
let record = Record()
precondition(record.stage == Phase.oLD && Phase.aLSO == Phase.nEW && Phase.allCases.count == 2)
let restored = try JSONDecoder().decode(Record.self, from: JSONEncoder().encode(record))
precondition(restored.stage.description == "OLD" && Phase.dONE.rawValue == 2)
let job = Job()
precondition(job.id == 8 && job.count == nil && job.status == nil && State.cLOSED.rawValue == 20)
let a = Settings()
let b = try JSONDecoder().decode(Settings.self, from: JSONEncoder().encode(a))
precondition(b.id == 9007199254740993 && b.flag == 42 && b.label == nil && b.enabled == nil)
precondition(SampleConstants.tEXT == "你好\n\"Tars\"\\demo\t!")
""")
        cmd = ["swiftc", "gen/Sample/SampleTypes.swift", "gen/Edge/EdgeTypes.swift",
               "gen/Aliases/AliasesTypes.swift", "main.swift"]
    elif lang == "objc":
        (cwd / "main.m").write_text(r"""
#import "SampleDefaults.h"
#import "EdgeBoundaries.h"
int main(void) {
    @autoreleasepool {
        EdgeJob *job = [EdgeJob new];
        if (job.id != 8 || job.count != 8 || job.status != 20 || job.nextState != 20 || job.initial != 10) return 2;
        SampleSettings *a = [SampleSettings new];
        return a.id != 9007199254740993LL || a.flag != 42 || !a.enabled ||
               ![a.label isEqualToString:@"你好\n\"Tars\"\\demo\t!"];
    }
}
""")
        cmd = ["clang", "-fobjc-arc", "-framework", "Foundation", "-Igen", "gen/SampleDefaults.m", "gen/EdgeBoundaries.m", "main.m"]
    elif lang == "cpp":
        (cwd / "main.cpp").write_text(r"""
#include "Defaults.h"
#include "Boundaries.h"
#include "Aliases.h"
int main() {
    Aliases::Record record;
    Aliases::Phase parsed;
    if (record.stage != Aliases::OLD || Aliases::etos(Aliases::NEW) != "OLD" ||
        Aliases::stoe("ALSO", parsed) != 0 || parsed != Aliases::NEW || Aliases::DONE != 2) return 3;
    Edge::Job job;
    if (job.id != 8 || job.count != 8 || job.status != 20 || job.nextState != 20 || job.initial != 10) return 2;
    Sample::Settings a, b;
    tars::TarsOutputStream<tars::BufferWriter> out;
    a.writeTo(out);
    tars::TarsInputStream<tars::BufferReader> in;
    in.setBuffer(out.getBuffer(), out.getLength());
    b.readFrom(in);
    return !(a == b && b.id == 9007199254740993LL && b.flag == 42 && b.enabled &&
             b.limit == 20 && b.label == "你好\n\"Tars\"\\demo\t!");
}
""")
        lib = Path(os.getenv("TARSCPP_INSTALL") or os.getenv("TARSCPP_BUILD_DIR") or ROOT / "cpp/build-tarsc") / "lib"
        if not (lib / "libtarsutil.a").exists():
            lib = ROOT / "cpp/build/lib"
        cmd = [os.getenv("CXX", "c++"), "-std=c++17", "-Igen", *cpp_includes(), "main.cpp",
               "-L" + str(lib), "-ltarsservant", "-ltarsutil", "-lpthread", "-ldl"]
    elif lang == "c":
        tup = ROOT / "tup/tup-c"
        cc = os.getenv("CC", "cc")
        execute([cc, "-I" + str(tup), "-c", tup / "Tars_c.c", "-o", "runtime.o"], cwd)
        (cwd / "main.c").write_text(r"""
#include "Defaults.h"
#include "Boundaries.h"
#include <string.h>
int main(void) {
    Edge_Job *job = Edge_Job_new();
    if (!job || job->id != 8 || job->count != 8 || job->status != 20 || job->nextState != 20 || job->initial != 10)
        return 2;
    Edge_Job_del(&job);
    Sample_Settings *a = Sample_Settings_new(), *b = Sample_Settings_new();
    TarsOutputStream *os = TarsOutputStream_new();
    TarsInputStream *is = TarsInputStream_new();
    if (!a || !b || a->writeTo(a, os) ||
        TarsInputStream_setBuffer(is, TarsOutputStream_getBuffer(os), TarsOutputStream_getLength(os)) ||
        b->readFrom(b, is)) return 1;
    int bad = b->id != 9007199254740993LL || b->flag != 42 || !b->enabled ||
              strcmp(JString_data(b->label), "你好\n\"Tars\"\\demo\t!");
    Sample_Settings_del(&a); Sample_Settings_del(&b);
    TarsInputStream_del(&is); TarsOutputStream_del(&os);
    return bad;
}
""")
        cmd = [cc, "-std=c99", "-I" + str(tup), "-Igen", "gen/Defaults.c", "gen/Boundaries.c", "main.c", "runtime.o"]
    else:
        raise ValueError(lang)
    execute([*cmd, "-o", "probe"], cwd)
    execute(["./probe"], cwd)


def store_constants(lang, cwd, cp):
    src = GUIDE / "idl/modules/store"
    execute([compiler_path(), "merge", "--out=Store.tars", src / "Page.tars"], cwd)
    for directory in ("split", "merged"):
        if directory == "split":
            # Reproduce the common pattern of adding a selected input after a glob.
            shutil.copytree(src, cwd / "store")
            execute(["bash", "-ec", '"$1" --"$2"_out=split store/*.tars store/Page.tars',
                     "tarsc", compiler_path(), lang], cwd)
        else:
            execute([compiler_path(), f"--{lang}_out=merged", "Store.tars"], cwd)
        if lang == "java":
            (cwd / "Read.java").write_text("""class Read {
    public static void main(String[] args) {
        if (new store.Page().getCount() != store.StoreConst.PER_PAGE) throw new AssertionError();
        System.out.println(store.StoreConst.PER_PAGE + " " + store.StoreConst.STATUS);
    }
}""")
            execute([javac_path(), "-proc:none", "-cp", cp, "-d", directory, "Read.java",
                     *cwd.glob(directory + "/store/*.java")], cwd)
            main = "Read"
        else:
            (cwd / "Read.kt").write_text("""fun main() {
    check(store.Page().count == store.StoreConsts.PER_PAGE)
    println("${store.StoreConsts.PER_PAGE} ${store.StoreConsts.STATUS}")
}""")
            execute([os.getenv("KOTLINC", "kotlinc"), "-cp", cp, "-d", directory, "Read.kt",
                     *cwd.glob(directory + "/store/*.kt")], cwd)
            main = "ReadKt"
        execute([Path(javac_path()).with_name("java"), "-cp", directory + os.pathsep + cp, main], cwd,
                expected="10 21")
