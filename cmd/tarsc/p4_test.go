package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoAndPythonCompatibility(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "shared.tars")
	service := filepath.Join(root, "svc.tars")
	put := func(file, data string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	put(base, `module base {
 enum State { ok=1, err };
 struct Item { 0 require int id; 1 optional string msg="hello"; 2 optional State code=ok; 3 optional unsigned int count; };
 };`)
	put(service, "#include \"shared.tars\"\n"+`module svc {
 interface Echo { int echo(base::Item req, out base::Item rsp); void ping(); };
 };`)
	generate := func(tool string, args ...string) {
		t.Helper()
		flags, err := compatArgs(tool, args)
		if err != nil {
			t.Fatal(err)
		}
		if NewCLI().Run(flags) != 0 {
			t.Fatalf("%s %q failed", tool, flags)
		}
	}
	read := func(file string, expected ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range expected {
			if !strings.Contains(string(b), part) {
				t.Errorf("%s missing %q", file, part)
			}
		}
		return string(b)
	}
	generate("tars2go", "-outdir", filepath.Join(root, "gen"), "-I", "example.org/api/base", "-include", root, service)
	read("gen/svc/Echo.tars.go", `"example.org/api/base"`, "AddServant(", "tarstrace", "EchoWithContext(")
	read("gen/base/shared.go", "st.Code = State_Ok", `st.Msg = "hello"`, "uint32")
	generate("tars2go", "-outdir", filepath.Join(root, "cycle"), "-module-cycle", "-add-servant=false", "-without-trace", "-json-omitempty", service)
	s := read("cycle/svc/svc/Echo.tars.go", `shared_base "shared/base"`, "*shared_base.Item")
	if strings.Contains(s, "AddServant(") || strings.Contains(s, "tarstrace") {
		t.Fatal("disabled Go features emitted")
	}
	read("cycle/shared/base/shared.go", "omitempty")
	out := filepath.Join(root, "python package")
	generate("tars2py", "--dir", out, base, service)
	read("python package/svc.py", "from . import shared as _tars_dep0", "_tars_dep0.Item", "from tars.kernel", "class Echo(Servant)", "class EchoProxy:", "class EchoPrxCallback", "def async_ping(", "def async_response_echo(")
	put(filepath.Join(out, "__init__.py"), "# application-owned")
	generate("tars2python", service, "--dir="+out)
	read("python package/__init__.py", "# application-owned")
	if NewCLI().Run([]string{"--python_out=" + out, base, service}) != 0 {
		t.Fatal("native Python generation failed")
	}
	read("python package/svc/svc.py", "import base.shared as _tars_dep0", "_tars_dep0.Item")
}
