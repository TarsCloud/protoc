"""RPC checks where a successful process exit alone is not sufficient."""
import shutil
import socket
import struct

from checks.commands import EXACT_IDS
from checks.core import DEMO, GUIDE, SUITE, compiler_path, execute, go_env, require, service


def unsafe_ids(cwd):
    execute([compiler_path(), "--go_out=gen/go", GUIDE / "UserService.tars"], cwd)
    shutil.copy(SUITE / "fixtures/unsafe.go.in", cwd / "unsafe.go")
    execute(["go", "run", "-mod=mod", "unsafe.go"], cwd, go_env(cwd), "unsafe ids rejected")


def exact_ids(cwd, lang):
    with service(lang + "-exact", cwd):
        execute(["bash", DEMO / "run.sh", "go-exact"], cwd)
        lines = (cwd / "command.log").read_text().splitlines()
        actual = [int(line) for line in lines if line.lstrip("-").isdigit()]
        require(actual == EXACT_IDS,
                f"Incorrect int64 RPC round trip: {actual}")


def broken_frames(cwd):
    work = cwd / "unknown"
    work.mkdir()
    shutil.copy(SUITE / "fixtures/unknown.go.in", work / "unknown.go")
    execute(["go", "run", "-mod=mod", "unknown.go"], work, go_env(work), "unknown routes rejected")
    require((cwd / "server.log").read_text().count("Unknown object or method") >= 2,
            "PHP did not reject both unknown routes")

    # The following healthy Go RPC must still succeed after each peer disconnects.
    for length, payload in ((3, b""), (1048577, b""), (20, b"x")):
        with socket.create_connection(("127.0.0.1", 10001), timeout=5) as peer:
            peer.sendall(struct.pack("!I", length) + payload)
            peer.shutdown(socket.SHUT_WR)
            try:
                require(not peer.recv(1), "Invalid frame accepted")
            except ConnectionResetError:
                pass


def failures(project, env, start):
    # Only the disposable server copy receives fault injection.
    server = project / "cmd/server/main.go"
    source = server.read_text().replace("import (", 'import (\n "errors"\n "time"', 1)
    # Observe the decoded request on the disposable peer, including a missing call.
    source = source.replace("import (", 'import (\n "os"', 1).replace(
        'if user.Name == "" {', r'''if user.Name == "小林 🌏\n\"" && user.Id == 42 && len(user.Tags) == 0 &&
        len(user.Attrs) == 2 && user.Attrs["one"] == "一" && user.Attrs["two"] == "二" {
        if err := os.WriteFile("received", []byte("ok"), 0600); err != nil { return -1, err }
    }
    if user.Name == "" {''')
    server.write_text(source.replace('return "Hello, " + name, nil', '''
    if no == -1 { return "", errors.New("rejected") }
    if no == -2 { time.Sleep(2*time.Second) }
    return "Hello, " + name, nil'''))
    shutil.copy(SUITE / "fixtures/errors.go.in", project / "errors.go")
    execute(["go", "build", "-mod=mod", "-o", "fault-server", "./cmd/server"], project, env)
    with service("server", project, ["./fault-server", *start[1:]]):
        execute(["./hello-client"], project, dict(env, TARS_EXPECT_LANG="go"), "Hello, Tars 42")
        require((project / "received").is_file(), "Missing Unicode update payload")
        execute(["go", "run", "-mod=mod", "errors.go"], project, env, "error handling OK", timeout=45)


def rejected_call(lang, cwd, env):
    work = cwd / "rejection"
    work.mkdir()
    execute([compiler_path(), "--go_out=gen/go", GUIDE / "Hello.tars", GUIDE / "UserService.tars"], work)
    server = (DEMO / "server.go").read_text().replace("import (", 'import (\n "errors"', 1)
    (work / "server.go").write_text(server.replace('return "Hello, " + name, nil',
                                                   'return "", errors.New("rejected")'))
    shutil.copy(DEMO / "server.conf", work)
    execute(["go", "build", "-mod=mod", "-o", "server", "server.go"], work, go_env(work))
    with service("server", work, ["./server", "--config=server.conf"]):
        execute(["bash", DEMO / "run.sh", lang], work, env, error="Hello RPC failed")
