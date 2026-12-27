package main

import (
	"os"
	"strings"
	"testing"
)

// Keep the version switches, output paths and defaults covered even in a
// Go-only checkout. test/compat/test_historical.sh compiles the callers.
func TestHistoricalProfiles(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	projectFile(t, root, "First.tars", `module M {
        enum Code { Good = 7, Bad };
        struct Msg { 0 optional Code code; };
        interface Service { Code run(Msg req, out Code status); void ping(); };
    };`)
	projectFile(t, root, "Second.tars", `module M { const int LIMIT = 42; };`)
	check := func(path string, parts ...string) {
		t.Helper()
		got := projectRead(t, path)
		for _, part := range parts {
			if strings.HasPrefix(part, "!") {
				if strings.Contains(got, part[1:]) {
					t.Errorf("%s contains %s", path, part[1:])
				}
			} else if !strings.Contains(got, part) {
				t.Errorf("%s missing %s", path, part)
			}
		}
	}
	legacyRun(t, "tars2cpp", "--dir=cpp", "First.tars")
	check("cpp/First.h", "tars::JSONVERSION", "std::move(req)", `_json->value["status"], false`, `_obj->value["tars_ret"]`)
	legacyRun(t, "tars2cpp", "--unjson", "--dir=binary", "First.tars")
	check("binary/First.h", "!JSONVERSION", "!JsonInput::", "std::move(req)")
	legacyRun(t, "tars2node", "--ts", "--client", "--dir=ts", "First.tars")
	check("ts/FirstProxy.ts", "export interface SharedFunctionInfo", "run: SharedFunctionInfo", "export namespace Code", "tarsEncoder", "tupDecoder")
	legacyRun(t, "tars2node", "--dts", "--client", "--dir=dts", "First.tars")
	check("dts/FirstProxy.d.ts", "run: SharedFunctionInfo", "tars_ping: SharedFunctionInfo")
	legacyRun(t, "tars2android", "--dir=android", "First.tars")
	check("android/prx/M/Msg.java", "public Object clone()", "public boolean equals(", "public int hashCode()")
	legacyRun(t, "tars2cs", "--runtime=wup", "--dir=cs", "Second.tars", "First.tars")
	check("cs/Com/QQ/M/M_const.cs", "enum Code", "LIMIT = 42")
	if _, err := os.Stat("cs/Com/QQ/M/Second_const.cs"); !os.IsNotExist(err) {
		t.Error("unexpected file-scoped definitions")
	}
	legacyRun(t, "tars2python", "--runtime=legacy", "--dir=py", "First.tars")
	check("py/com/qq/M/First.py", "from tars.__rpc import ServantProxy", "ServiceProxy(ServantProxy)", "!tars.kernel")
	legacyRun(t, "tars2python", "--dir=kernel", "First.tars")
	check("kernel/First.py", "from tars.kernel", "!tars.__rpc")
	legacyRun(t, "tars2php", "--runtime=protocol", "--dir=php", "First.tars")
	check("php/M/First.php", `extends \Tars\Protocol\TarsStruct`, `extends \Tars\Client\CommunicatorConfig`, "function run($req, &$status)", "!TARS_Struct")
	if _, err := compatArgs("tars2php", []string{"--wup", "--runtime=protocol", "First.tars"}); err == nil {
		t.Error("mixed PHP runtimes")
	}
	projectRun(t, "", "--rust_out=enum_default=first:first", "--rust_out=zero", "First.tars")
	check("first/First.rs", "Self::Good")
	check("zero/First.rs", "Self(0)")
	projectRun(t, "enum_default", "--rust_out=enum_default=bad:bad", "First.tars")
}

func TestLegacySDK(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	projectFile(t, root, "Sample.tars", `module Demo {
		const int Answer = 42;
		struct Msg { 0 require int id; };
		interface Echo { int echo(Msg req); };
	};`)
	for _, tc := range []struct{ tool, switchArg, file string }{
		{"tars2android", "--agent", "prx/Demo/EchoAgent.java"},
		{"tars2cs", "--runtime=wup", "Com/QQ/Demo/Demo_const.cs"},
		{"tars2python", "--runtime=legacy", "com/qq/Demo/Sample.py"},
		{"tars2php", "--tup", "Sample_wup.php"},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			legacyRun(t, tc.tool, "--legacy-sdk", "--dir=profile", "Sample.tars")
			legacyRun(t, tc.tool, tc.switchArg, "--dir=explicit", "Sample.tars")
			if projectRead(t, "profile/"+tc.file) != projectRead(t, "explicit/"+tc.file) {
				t.Errorf("--legacy-sdk differs from %s", tc.switchArg)
			}
		})
	}
	for tool, bad := range map[string]string{
		"tars2cs": "--runtime=tup", "tars2python": "--runtime=kernel", "tars2php": "--composer",
	} {
		if _, err := compatArgs(tool, []string{bad, "--legacy-sdk", "Sample.tars"}); err == nil {
			t.Errorf("%s accepted --legacy-sdk with %s", tool, bad)
		}
	}
}
