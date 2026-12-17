"""Exercise the independent publishers and an application without IDL."""
import json
import os
import shlex
import shutil

from checks.commands import blocks
from checks.core import bash, compiler_path, execute, require

TEAMS = ("common", "account", "order", "payment")


def check_owners(cwd, tree, schema):
    for team in TEAMS:
        directory = tree / team
        listed = shlex.split((directory / "inputs.args").read_text())
        owned = sorted(str(p.relative_to(cwd)) for p in directory.rglob("*.tars"))
        require(sorted(listed) == owned, f"Incorrect team ownership: {team}")
    allowed = {
        "common": set(), "account": {"common"},
        "order": {"common", "account/AccountTypes.tars"},
        "payment": {"common", "order/OrderTypes.tars"},
    }
    for file in json.loads(schema.read_text())["file"]:
        team = file["name"].split("/")[0]
        for dep in file.get("dependencies", []):
            owner = dep.split("/")[0]
            require(owner == team or owner in allowed[team] or dep in allowed[team],
                    f'Forbidden team dependency: {file["name"]} -> {dep}')


def publish_teams(cwd, env):
    page = "multi-team.md"
    publish, consume, _, layers, _, _ = blocks(page, "sh")
    execute(bash(layers), cwd, env)
    setup, *commands = publish.splitlines()
    require(len(commands) == len(TEAMS), "Expected one publish command per team")
    execute(bash(setup), cwd, env)
    tree = cwd / "idl/commerce"
    lock, = blocks(page, "text")
    (cwd / "sdk.args").write_text(lock)
    require(len(lock.splitlines()) == len(TEAMS), "Expected four publishers")
    # Each producer gets only its own inputs and permitted upstream models.
    for team, line, command in zip(TEAMS, lock.splitlines(), commands):
        producer = cwd / "producers" / team
        source = producer / "idl/commerce"
        shutil.copytree(tree / team, source / team)
        if team != "common":
            shutil.copytree(tree / "common", source / "common")
        for upstream in ("account", "order"):
            if TEAMS.index(team) > TEAMS.index(upstream):
                (source / upstream).mkdir()
                model = upstream.title() + "Types.tars"
                shutil.copy(tree / upstream / model, source / upstream)
        execute(bash(setup + "\n" + command), producer, env)
        path = line.split("=", 1)[1]
        shutil.copy(producer / path, cwd / path)
        data = json.loads((cwd / path).read_text())
        require(sorted(f["name"] for f in data["file"]) ==
                sorted(str(p.relative_to(tree)) for p in (tree / team).glob("*.tars")),
                f"Incorrect publication: {team}")
    shutil.rmtree(cwd / "producers")
    buyer = tree / "account/AccountTypes.tars"
    original = buyer.read_text()
    buyer.write_text(original.replace("long buyerId;", "long buyerId;\n        1 optional string nickname;"))
    account, = [line for line in publish.splitlines() if "account-v2.json" in line]
    execute(bash(account.replace("account-v2.json", "account-v3.json")), cwd, env)
    data = json.loads((cwd / "releases/account-v3.json").read_text())
    model, = [f for f in data["file"] if f["name"] == "account/AccountTypes.tars"]
    fields = model["namespaces"][0]["structs"][0]["fields"]
    require([(f["name"], f["tag"], f.get("is_required", False), f["type"]["builtin"]) for f in fields]
            == [("buyerId", 0, True, "long"), ("nickname", 1, False, "string")], "Incorrect v3 schema")
    for version, field in (("broken", "0 require string buyerId;"),
                           ("moved", "1 require long buyerId;"),
                           ("required", "0 require long buyerId; 1 require string region;")):
        buyer.write_text(original.replace("0 require long buyerId;", field))
        execute(bash(account.replace("account-v2.json", f"account-{version}.json")), cwd, env)
    buyer.write_text(original)
    return consume


def consume_teams(cwd, env, consume, runtime):
    _, _, run, _, models, matrix = blocks("multi-team.md", "sh")
    execute([compiler_path(), "--descriptor_set_in=releases/account-v2.json", "--python_out=bad",
             "account/AccountTypes.tars"], cwd, env, error="missing dependency.*common/")
    minimal = cwd / "minimal"
    (minimal / "layers").mkdir(parents=True)
    for name in ("account-models-v2", "order-models-v3", "common-models-v1"):
        shutil.copy(cwd / "layers" / (name + ".json"), minimal / "layers")
    execute(bash(models), minimal, env)
    require({p.stem for p in (minimal / "buyer").rglob("*.py")} == {"__init__", "AccountTypes"},
            "Expected standalone account model")
    require({p.stem for p in (minimal / "report").rglob("*.py")} ==
            {"__init__", "OrderTypes", "Money", "AccountTypes"}, "Incorrect model-only delivery")
    sources = [cwd / "layers/common-models-v1.json"]
    for api, version in (("account", "v2"), ("order", "v3"), ("payment", "v1")):
        sources.append(cwd / f"layers/{api}-models-{version}.json")
        inputs = sources + [cwd / f"layers/{api}-api-{version}.json"]
        execute([compiler_path(), *["--descriptor_set_in=" + str(p) for p in inputs],
                 "--python_out=api-" + api], cwd, env)
        require([p.stem for p in (cwd / ("api-" + api)).rglob("*Service.py")] == [api.title() + "Service"],
                "Incorrect service split")
    lock = cwd / "sdk.args"
    old = lock.read_text()
    new = old.replace("account-v2", "account-v3")
    missing = "\n".join(line for line in old.splitlines() if "account-v2" not in line)
    for contents, message in ((missing, "missing dependency"),
                              (old + "\n--descriptor_set_in=releases/account-v3.json", "duplicate descriptor name")):
        lock.write_text(contents)
        execute([compiler_path(), "@sdk.args", "--python_out=bad"], cwd, env, error=message)
        require(not (cwd / "bad").exists(), "Partial delivery after descriptor failure")
    failures = {"broken": "type mismatch", "moved": "require field not exist, tag: 1",
                "required": "require field not exist, tag: 1"}
    versions = {"v2": old, "v3": new, "rollback": old}
    versions.update({v: old.replace("account-v2", "account-" + v) for v in failures})
    for version, contents in versions.items():
        lock.write_text(contents)
        dest = cwd / version
        dest.mkdir()
        shutil.copy(lock, dest)
        shutil.copytree(cwd / "releases", dest / "releases")
        execute(bash(consume), dest, env)
        for sdk in ("pay", "report"):
            model = (dest / sdk / "Accounts/AccountTypes.py").read_text()
            require(("nickname" in model) == (version == "v3"), "Incorrect account version")
        require({p.stem for p in (dest / "report").rglob("*.py")} ==
                {"__init__", "OrderTypes", "Money", "AccountTypes"}, "Unexpected report dependencies")
        require({p.stem for p in (dest / "pay").rglob("*Service.py")} == {"PaymentService"}, "Wrong API subset")
    if not runtime:
        return
    python = os.getenv("TARSPYTHON_BIN") or "python3"
    reader, io = blocks("multi-team.md", "python")
    (cwd / "order_io.py").write_text(io)
    values = "9007199254740993 42 9900 CNY"
    expected = [("v2", "write", "old", None), ("v3", "write", "new", None),
                ("v2", "read", "old", "None"), ("v3", "read", "old", "''"),
                ("v3", "read", "new", "'Lin'"), ("rollback", "read", "new", "None")]
    require(len(matrix.splitlines()) == len(expected), "Incomplete version matrix")
    for line, (version, action, filename, suffix) in zip(matrix.splitlines(), expected):
        path, interpreter, *args = shlex.split(line)
        require(path == f"PYTHONPATH={version}/report" and interpreter == "python3" and
                args == ["order_io.py", action, filename + ".bin"], "Invalid SDK command: " + line)
        execute([python, *args], cwd, dict(env, PYTHONPATH=path.split("=")[1]),
                values + " " + suffix if suffix else None)
    require((cwd / "old.bin").read_bytes() != (cwd / "new.bin").read_bytes(), "Missing nickname payload")
    for version, message in failures.items():
        execute([python, "order_io.py", "read", "old.bin"], cwd, dict(env, PYTHONPATH=version + "/report"),
                error=message)
    (minimal / "read_order.py").write_text(reader)
    execute([python, "read_order.py"], minimal, dict(env, PYTHONPATH="report"), values)
    require(shlex.split(run) == ["PYTHONPATH=report", "python3", "read_order.py"], "Incorrect report invocation")
    app = cwd / "report-app"
    app.mkdir()
    (app / "read_order.py").write_text(reader)
    for version in ("v2", "v3", "rollback"):
        shutil.copytree(cwd / version / "report", app / "report")
        isolated = dict(env, PYTHONPATH="report")
        execute([python, "read_order.py"], app, isolated, "9007199254740993 42 9900 CNY")
        execute([python, "-c", "from Payments.PaymentService import PaymentServiceProxy; "
                 "from Payments.PaymentTypes import Receipt; print(Receipt().purchase.buyer.buyerId)"],
                cwd / version, dict(env, PYTHONPATH="pay"), "0")
        shutil.rmtree(app / "report/Finance")
        execute([python, "read_order.py"], app, isolated, error="No module named 'Finance")
        shutil.rmtree(app / "report")
