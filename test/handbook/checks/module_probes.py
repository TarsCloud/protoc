"""Compile external enum constants and check values in each affected SDK."""
import os
from pathlib import Path

from checks.core import GUIDE, ROOT, compiler_path, cpp_includes, execute, go_env


def enum_constants(lang, cwd):
    cwd.mkdir()
    flags = {"swift": "models_only,namespaced:", "node": "runtime=tars:", "typescript": "runtime=tars:"}
    src = GUIDE / "idl/modules"
    opts = ["--go_opt=module=example.com/hello/gen"] if lang == "go" else []
    execute([compiler_path(), f"--{lang}_out={flags.get(lang, '')}gen", *opts,
             src / "Common.tars", src / "Policy.tars"], cwd)
    if lang == "go":
        (cwd / "main.go").write_text('''package main
import ("example.com/hello/gen/policy"; "example.com/hello/gen/common")
func main() {
    var external common.State = policy.EXTERNAL
    if external != 21 || policy.LOCAL != 20 { panic("invalid enum") }
}
''')
        execute(["go", "run", "-mod=mod", "main.go"], cwd, go_env(cwd))
    elif lang == "python":
        execute([os.getenv("TARSPYTHON_BIN") or "python3", "-c",
                 "from Policy.Policy import EXTERNAL, LOCAL; print(LOCAL, EXTERNAL)"],
                cwd, dict(os.environ, PYTHONPATH="gen"), "20 21")
    elif lang in ("node", "typescript"):
        (cwd / "node_modules").symlink_to(Path(os.environ["NODE_TEST_ROOT"]).resolve() / "node_modules")
        if lang == "typescript":
            execute(["node", "node_modules/typescript/bin/tsc", "--strict", "--skipLibCheck",
                     "--target", "ES2020", "--module", "commonjs", "--types", "node",
                     "gen/CommonTars.ts", "gen/PolicyTars.ts"], cwd)
        execute(["node", "-e", 'const {Policy:p}=require("./gen/PolicyTars"); console.log(p.LOCAL,p.EXTERNAL)'],
                cwd, expected="20 21")
    elif lang == "cpp":
        (cwd / "main.cpp").write_text('''#include "Policy.h"
static_assert(Policy::LOCAL == 20 && Policy::EXTERNAL == 21, "wrong enum");
''')
        execute([os.getenv("CXX", "c++"), "-std=c++17", "-Igen", *cpp_includes(),
                 "-fsyntax-only", "main.cpp"], cwd)
    elif lang == "csharp":
        (cwd / "Main.cs").write_text('''class Check {
    static int Main() {
        Common.State other = Policy.PolicyConst.EXTERNAL;
        return (int)other == 21 && (int)Policy.PolicyConst.LOCAL == 20 ? 0 : 1;
    }
}''')
        compile_cs(cwd, "gen/*/*.cs")
    elif lang == "swift":
        (cwd / "main.swift").write_text('''let state: Common_State = Policy_PolicyConstants.eXTERNAL
precondition(state.rawValue == 21 && Policy_PolicyConstants.lOCAL.rawValue == 20)
''')
        execute(["swiftc", *cwd.glob("gen/*/*.swift"), "main.swift", "-o", "probe"], cwd)
        execute(["./probe"], cwd)
    else:
        raise ValueError(lang)
    if lang in ("cpp", "node", "typescript"):
        enum_order(lang, cwd, src)


def compile_cs(cwd, pattern):
    compiler = ["mono", os.environ["CSC_EXE"]] if os.getenv("CSC_EXE") else ["csc"]
    execute([*compiler, "-nologo", "-out:probe.exe", *cwd.glob(pattern), "Main.cs"], cwd)
    execute(["mono", "probe.exe"], cwd)


def native_pair(lang, cwd):
    if lang == "c":
        tup = ROOT / "tup/tup-c"
        (cwd / "check.c").write_text('''#include "Orders.h"
int main(void) {
    Orders_Pair *p = Orders_Pair_new();
    if (!p) return 1;
    int bad = p->current != Orders_State_READY || p->other != Common_State_READY ||
        p->current != 20 || p->other != 21;
    TarsOutputStream *out = TarsOutputStream_new();
    TarsInputStream *in = TarsInputStream_new();
    Orders_Pair *copy = Orders_Pair_new();
    if (!out || !in || !copy || p->writeTo(p, out) ||
        TarsInputStream_setBuffer(in, TarsOutputStream_getBuffer(out), TarsOutputStream_getLength(out)) ||
        copy->readFrom(copy, in) || copy->current != 20 || copy->other != 21) return 2;
    Orders_Pair_del(&copy);
    TarsOutputStream_del(&out);
    TarsInputStream_del(&in);
    Orders_Pair_del(&p);
    return bad;
}''')
        for directory in ("gen/c-pair", "legacy"):
            if directory == "legacy":
                execute([compiler_path(), "--c_out=legacy", "idl/modules/Common.tars", "idl/modules/Orders.tars"], cwd)
            execute([os.getenv("CC", "cc"), "-std=c99", "-I" + str(tup), "-I" + directory,
                     tup / "Tars_c.c", *cwd.glob(directory + "/*.c"), "check.c", "-o", "probe"], cwd)
            execute(["./probe"], cwd)
    else:
        execute([compiler_path(), "merge", "--out=Both.tars", "idl/modules/Orders.tars"], cwd)
        execute([compiler_path(), "--objc_out=models_only:both", "Both.tars"], cwd)
        for directory, header in (("gen/objc-pair", "OrdersOrders.h"), ("both", "OrdersBoth.h")):
            (cwd / "main.m").write_text('#import "' + header + '"\n' + '''
int main(void) {
    @autoreleasepool {
        OrdersPair *pair = [OrdersPair new];
        return ![pair.external isKindOfClass:CommonUser.class] ||
               ![pair.local isKindOfClass:OrdersUser.class] ||
               pair.current != 20 || pair.other != 21;
    }
}''')
            execute(["clang", "-fobjc-arc", "-framework", "Foundation", "-I" + directory,
                     *cwd.glob(directory + "/*.m"), "main.m", "-o", "probe"], cwd)
            execute(["./probe"], cwd)


def enum_order(lang, cwd, src):
    common = (src / "Common.tars").read_text()
    policy = (src / "Policy.tars").read_text().replace('#include "Common.tars"', '')
    for name, text in (("Forward", policy + common), ("Ordered", common + policy)):
        (cwd / f"{name}.tars").write_text(text)
        opt = "" if lang == "cpp" else "runtime=tars:"
        execute([compiler_path(), f"--{lang}_out={opt}gen", f"{name}.tars"], cwd)
        if lang == "cpp":
            (cwd / "order.cpp").write_text(f'''#include "{name}.h"
static_assert(Policy::LOCAL == 20 && Policy::EXTERNAL == 21, "wrong enum");
int main() {{ return Policy::Options().initial != Common::READY; }}
''')
            execute([os.getenv("CXX", "c++"), "-std=c++17", "-Igen", *cpp_includes(),
                     "order.cpp", "-o", "order"], cwd)
            execute(["./order"], cwd)
        else:
            if lang == "typescript":
                execute(["node", "node_modules/typescript/bin/tsc", "--strict", "--skipLibCheck",
                         "--target", "ES2020", "--module", "commonjs", "--types", "node",
                         f"gen/{name}Tars.ts"], cwd)
            execute(["node", "-e", f'const p=require("./gen/{name}Tars").Policy;'
                     'console.log(p.LOCAL,p.EXTERNAL,new p.Options().initial)'], cwd, expected="20 21 21")
