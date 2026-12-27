package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyExtras(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	projectFile(t, root, "Example.tars", `module Demo {
        enum State { First = 4, Last };
        struct Msg { 0 require int id; 1 optional string text; 2 optional State state; };
        struct Box { 0 require map<string, vector<Msg> > data; 1 optional unsigned int n; };
        interface Echo { int echo(Msg req, out string reply); int pingTest(int id); int other(int id); };
    };`)
	legacyRun(t, "tars2cpp", "--sql", "--xml=[echo,ping*]", "--tarsMaster", "--dir=cpp", "Example.tars")
	code := projectRead(t, "cpp/Example.h")
	for _, part := range []string{"util/tc_mysql.h", "tup/TarsXml.h", "toSql(", "fromSql(", "DB_INT", "DB_STR", "TC_Common::trim(this->text)", "JsonOutput::writeJson(this->data)", "setXmlFormat(", "readFromXmlString(", "writeToXmlString(", "tars_setMasterFlag(true)", "TARS_MASTER_KEY", `_obj->value["ret"]`, `_obj->value["reply"]`} {
		if !strings.Contains(code, part) {
			t.Errorf("missing %s", part)
		}
	}
	if strings.Count(code, "== tars::XMLVERSION") != 4 || strings.Count(code, "_masterContext(this, context, 0)") != 12 {
		t.Error("unexpected XML or master method selection")
	}
	legacyRun(t, "tars2cpp", "--xml", "--dir=xml", "Example.tars")
	xml := projectRead(t, "xml/Example.h")
	if strings.Contains(xml, "XMLVERSION") || strings.Contains(xml, "toSql(") || strings.Contains(xml, "TARS_MASTER_KEY") || !strings.Contains(xml, "writeToXml(") {
		t.Error("bare --xml must only add model helpers")
	}
	for _, charset := range []string{"UTF8", "GBK"} {
		legacyRun(t, "tars2android", "--with-charset="+charset, "--dir="+charset, "Example.tars")
	}
	legacyRun(t, "tars2android", "--with-charset", "GBK", "--dir=separate", "Example.tars")
	if _, err := compatArgs("tars2android", []string{"--with-charset=bad", "Example.tars"}); err == nil {
		t.Error("unknown Android charset")
	}
	if projectRead(t, "GBK/prx/Demo/Msg.java") != projectRead(t, "UTF8/prx/Demo/Msg.java") {
		t.Error("charset must remain a runtime stream option")
	}
	if _, err := compatArgs("tars2php", []string{"--composer", "--wup", "Example.tars"}); err == nil {
		t.Error("mixed PHP runtimes accepted")
	}
	for _, flag := range []string{"--wup", "--coder=Demo::Echo", "--header=foo", "--with-tars", "--check-default=false"} {
		t.Run(flag, func(t *testing.T) {
			dir := t.TempDir()
			legacyRun(t, "tars2php", flag, "--dir="+dir, "Example.tars")
			file := filepath.Join(dir, "Example_wup.php")
			src := projectRead(t, file)
			for _, part := range []string{"require_once('tars.php')", "class Msg extends c_struct", `return "Demo.Msg"`, "new c_map(new c_string,new c_vector(new Msg))", "$this->n = new c_int64", "$this->state = new c_int", "clone $this->id", "$this->id->read($_in,0,true)", "$this->text->read($_in,1,false)", "$this->state->write($_out,2)", "_skip_struct($_in)"} {
				if !strings.Contains(src, part) {
					t.Error(part)
				}
			}
			if strings.Contains(src, "EchoProxy") {
				t.Error("legacy --coder emitted RPC")
			}
			if php, err := exec.LookPath("php"); err == nil {
				if out, err := exec.Command(php, "-l", file).CombinedOutput(); err != nil {
					t.Fatal(string(out))
				}
			}
		})
	}
}

func TestMinimalNodeDependencies(t *testing.T) {
	stream, _ := filepath.Abs("../../../nodejs/stream")
	root := t.TempDir()
	t.Chdir(root)
	projectFile(t, root, "Leaf.tars", `module L { enum State { Ready = 1 }; struct Leaf { 0 require State state; }; struct Extra { 0 require int x; }; const int Limit = 3; };`)
	projectFile(t, root, "Unused.tars", `module U { struct Unused { 0 require int x; }; };`)
	projectFile(t, root, "Types.tars", "#include \"Leaf.tars\"\nmodule Lib { struct Used { 0 require map<string,vector<L::Leaf> > values; }; struct Other { 0 require int id; }; };")
	projectFile(t, root, "Root.tars", "#include \"Types.tars\"\n#include \"Unused.tars\"\nmodule App { struct Root { 0 require Lib::Used data; }; };")
	projectFile(t, root, "Api.tars", "#include \"Types.tars\"\nmodule App { interface Echo { Lib::Other echo(int id); }; };")
	legacyRun(t, "tars2node", "--ts", "--r-minimal", "--dir=ts", "Root.tars")
	if _, err := os.Stat("ts/UnusedTars.ts"); !os.IsNotExist(err) {
		t.Fatal("unused file generated")
	}
	leaf := projectRead(t, "ts/LeafTars.ts")
	if !strings.Contains(leaf, "interface Leaf ") {
		t.Error("missing nested type")
	}
	if !strings.Contains(leaf, "State") || strings.Contains(leaf, "Extra") || strings.Contains(leaf, "Limit") || strings.Contains(projectRead(t, "ts/RootTars.ts"), "Unused") {
		t.Error("pruned wrong symbols")
	}
	legacyRun(t, "tars2node", "--ts", "--web", "--r-reserved=L::Extra,L::Limit", "--dir=web", "Root.tars")
	web := projectRead(t, "web/LeafTars.ts")
	if !strings.Contains(web, "class Extra") || !strings.Contains(web, "Limit") || strings.Contains(projectRead(t, "web/TypesTars.ts"), "Other") {
		t.Error("reserved symbols")
	}
	legacyRun(t, "tars2node", "--client", "--r-minimal", "--dir=multi", "Api.tars", "Root.tars")
	types := projectRead(t, "multi/TypesTars.js")
	if !strings.Contains(types, "Lib.Other =") || !strings.Contains(types, "Lib.Used =") {
		t.Error("lost shared dependency")
	}
	projectRun(t, "Module::Member", "--node_out=runtime=tars,r-reserved=oops:bad", "Root.tars")
	projectRun(t, "optimize", "--node_out=runtime=tars,optimize=bad:bad", "Root.tars")
	legacyRun(t, "tars2node", "--ts", "--optimize=s", "--r-minimal", "--dir=explicit", "Root.tars", "Types.tars")
	if strings.Contains(projectRead(t, "explicit/TypesTars.ts"), "toBinBuffer(") {
		t.Error("explicit input lost optimization")
	}
	for _, mode := range []string{"s", "0"} {
		legacyRun(t, "tars2node", "--dts", "--stream-path="+stream, "--optimize="+mode, "--dir="+mode, "Leaf.tars")
	}
	js := projectRead(t, "s/LeafTars.js")
	dts := projectRead(t, "s/LeafTars.d.ts")
	if len(js) >= len(projectRead(t, "0/LeafTars.js")) || !strings.Contains(js, "_writeTo(") || !strings.Contains(js, "_readFrom(") {
		t.Error("invalid small model")
	}
	for _, helper := range []string{"_equal(", "toBinBuffer(", "readFromObject(", "static create(", "static new(", "toObject() {"} {
		if strings.Contains(js, helper) || strings.Contains(dts, helper) {
			t.Error(helper)
		}
	}
	if node, err := exec.LookPath("node"); err == nil {
		if _, err := os.Stat(filepath.Join(stream, "tars.js")); err == nil {
			out, err := exec.Command(node, "-e", `
const {L}=require("./s/LeafTars"), S=require(process.argv[1]), assert=require("assert");
const value=new L.Extra(), os=new S.TarsOutputStream();
assert.strictEqual(value.toObject,undefined);
value.x=123; value._writeTo(os);
assert.strictEqual(L.Extra._readFrom(new S.TarsInputStream(os.getBinBuffer())).x,123);
`, stream).CombinedOutput()
			if err != nil {
				t.Fatal(err, string(out))
			}
		}
	}
}
