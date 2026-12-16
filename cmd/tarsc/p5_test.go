package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNodeAndComposer(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "Echo.tars")
	write := func(file, value string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(src, `module Demo {
 struct Msg { 0 require string text; 1 optional vector<int> items; };
 interface Echo { int send(Msg input, out string result); };
 };`)
	run := func(ok bool, tool string, flags ...string) {
		t.Helper()
		args, err := compatArgs(tool, append(flags, "--dir", root, src))
		if err != nil || (NewCLI().Run(args) == 0) != ok {
			t.Fatalf("%s %q: %v", tool, args, err)
		}
	}
	check := func(name string, parts ...string) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range parts {
			if !strings.Contains(string(raw), part) {
				t.Fatalf("%s missing %q", name, part)
			}
		}
	}
	run(true, "tars2node", "--client", "--dts")
	check("EchoProxy.js", "@tars/rpc", "@tars/stream", "Demo.EchoProxy", "tars_invoke")
	check("EchoProxy.d.ts", "interface EchoProxy", "input: Demo.Msg", "result: string")
	run(true, "tars2node", "--server", "--ts")
	check("EchoImp.ts", "api.Demo.EchoImp.prototype.send")
	write(filepath.Join(root, "EchoImp.ts"), "// user implementation")
	run(true, "tars2node", "--server", "--ts")
	check("EchoImp.ts", "// user implementation")
	run(false, "tars2node", "--server", "--client")
	run(false, "tars2node", "--ts", "--dts")
	run(false, "tars2php", "--composer", "--appName=..", "--serverName=Server", "--objName=Obj")
	for _, server := range []string{"true", "false"} {
		run(true, "tars2php", "--composer", "--appName=App", "--serverName=Server", "--objName=Obj", "--namespacePrefix=Demo", "--withServant="+server)
		const dir = "App/Server/Obj/"
		check(dir+"classes/Msg.php", `namespace Demo\App\Server\Obj\classes;`, `new \TARS_Vector(\TARS::INT32)`)
		check(dir+"tars/Echo.tars", "interface Echo")
		if server == "true" {
			check(dir+"EchoServant.php", "interface EchoServant", "@param string $result =out=", "&$result")
		} else {
			check(dir+"EchoServant.php", "class EchoServant", "App.Server.Obj", "TUPAPIWrapper::putStruct", "TUPAPIWrapper::getString('result', 2")
		}
	}
}
