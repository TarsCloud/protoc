import shutil

from checks.commands import blocks, generate_page, snippet
from checks.core import GUIDE, SUITE, compiler_path, execute, go_env, require


def versions(cwd):
    original = (GUIDE / "UserService.tars").read_text()
    field = blocks("evolution.md", "cpp")[0].strip()
    anchor = "4 optional map<string, string> attrs;"
    require(original.count(anchor) == 1, "Update UserInfo evolution fixture")
    for name, text in (("v1", original), ("v2", original.replace(anchor, anchor + "\n        " + field))):
        (cwd / name).mkdir()
        (cwd / name / "UserService.tars").write_text(text)


def compatibility(cwd):
    versions(cwd)
    generate_page("evolution.md", cwd)
    (cwd / "compat.go").write_text(snippet("evolution.md", "compatibility"))
    env = go_env(cwd)
    execute(["go", "run", "-mod=mod", "compat.go"], cwd, env, "v1 <-> v2 OK")
    execute([compiler_path(), "--go_out=gen", SUITE / "fixtures/Changes.tars"], cwd)
    shutil.copy(SUITE / "fixtures/evolution.go.in", cwd / "evolution.go")
    execute(["go", "run", "-mod=mod", "evolution.go"], cwd, env, "evolution risks OK")
