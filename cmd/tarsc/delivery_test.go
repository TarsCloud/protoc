package main

import (
	"os"
	"strings"
	"testing"
)

func TestAndroidPublisherOwnership(t *testing.T) {
	root := t.TempDir()
	enterProject(t, root)
	for _, item := range []struct{ path, declaration string }{
		{"Row", "struct Row { 0 require int id; };"},
		{"State", "enum State { OK = 1 };"},
		{"cnst/NAME", "const int NAME = 1;"},
		{"FooPrx", "interface Foo { int find(int id); };"},
	} {
		for _, descriptor := range []bool{false, true} {
			out := "source"
			if descriptor {
				out = "replay"
			}
			path := out + "/prx/Shop/" + item.path + ".java"
			generate := func(owner, decl, want string) {
				file := projectFile(t, root, owner+"/Types.tars", "module Shop { "+decl+" };")
				arg := file
				if descriptor {
					projectRun(t, "", "-I", owner, "--descriptor_set_out="+owner+".json", file)
					arg = "--descriptor_set_in=" + owner + ".json"
				}
				projectRun(t, want, "--android_out=client:"+out, arg)
			}
			generate("one", item.declaration, "")
			before := projectRead(t, path)
			changed := strings.NewReplacer("int id", "string message", "= 1", "= 2").Replace(item.declaration)
			generate("two", changed, "conflicting outputs")
			if projectRead(t, path) != before {
				t.Fatal("overwrote " + path)
			}
			generate("one", changed, "")
			if projectRead(t, path) == before {
				t.Fatal("stale " + path)
			}
		}
	}
}

func TestFlatDownstreamImports(t *testing.T) {
	for _, stem := range []string{"Types", "TYPES"} {
		root := t.TempDir()
		enterProject(t, root)
		projectFile(t, root, "idl/a/Types.tars", "module A { struct Row { 0 require int id; }; };")
		projectFile(t, root, "idl/b/"+stem+".tars", "module B { struct Row { 0 require int id; }; };")
		projectFile(t, root, "idl/Middle.tars", "#include \"a/Types.tars\"\nmodule M { struct Entry { 0 require A::Row row; }; };")
		projectFile(t, root, "idl/Entry.tars", "#include \"Middle.tars\"\n#include \"b/"+stem+".tars\"\nmodule App { struct Order { 0 require M::Entry entry; 1 require B::Row row; }; };")
		projectFile(t, root, "idl/Second.tars", "#include \"b/"+stem+".tars\"\nmodule Y { struct Result { 0 require B::Row row; }; };")
		projectRun(t, "", "-I", "idl", "--descriptor_set_out=entry.json", "--include_imports", "idl/Entry.tars")
		for mode, input := range map[string][]string{
			"source": {"-I", "idl", "idl/Entry.tars"},
			"replay": {"--descriptor_set_in=entry.json", "Entry.tars"},
		} {
			for _, flag := range []string{"--cpp_out=bad", "--c_out=bad", "--python_out=layout=flat:bad", "--rust_out=bad", "--node_out=runtime=tars:bad", "--typescript_out=runtime=tars:bad"} {
				projectRun(t, "both map to", append([]string{flag}, input...)...)
				if mode == "source" {
					projectRun(t, "both map to", flag, "-I", "idl", "idl/Middle.tars", "idl/Second.tars")
				}
				if _, err := os.Stat("bad"); !os.IsNotExist(err) {
					t.Fatal("partial output", flag)
				}
			}
			projectRun(t, "", append([]string{"--python_out=py/" + mode, "--go_out=go/" + mode}, input...)...)
		}
	}
}

func TestGeneratedFieldCollisions(t *testing.T) {
	root := t.TempDir()
	enterProject(t, root)
	for _, item := range []struct{ flag, field string }{
		{"--go_out=gen", "writeTo"}, {"--go_out=gen", "resetDefault"}, {"--python_out=gen", "toBuffer"},
		{"--python_out=gen", "fromBuffer"}, {"--cpp_out=gen", "display"}, {"--cpp_out=gen", "writeToJson"},
		{"--node_out=runtime=tars:gen", "toObject"}, {"--typescript_out=runtime=tars:gen", "toBinBuffer"},
	} {
		source := "module Shop { struct Data { 0 require int " + item.field + "; }; };"
		file := projectFile(t, root, "Data.tars", source)
		projectRun(t, "conflicts with generated member", item.flag, file)
		projectFile(t, root, "Data.tars", strings.Replace(source, item.field, item.field+"Value", 1))
		projectRun(t, "", item.flag, file)
	}
	file := projectFile(t, root, "Data.tars", "module Shop { struct Data { 0 require int id; 1 require int Id; }; };")
	projectRun(t, "both map to", "--go_out=gen", file)
}

func TestOutputFileAsParent(t *testing.T) {
	root := t.TempDir()
	enterProject(t, root)
	src := projectFile(t, root, "Data.tars", localTypes)
	for _, pair := range [][]string{
		{"--cpp_out=partial", "--manifest_out=partial/Data.h/manifest.json"},
		{"--dependency_out=partial", "--descriptor_set_out=partial/sdk.json"},
		{"--cpp_out=partial/gen.zip", "--manifest_out=partial/GEN.ZIP/meta"},
		{"--cpp_out=partial", "--go_out=partial/Data.h/go"},
	} {
		for i := 0; i < 2; i++ {
			projectRun(t, "output path conflict", pair[i], pair[1-i], src)
			if _, err := os.Stat("partial"); !os.IsNotExist(err) {
				t.Fatal("partial output", pair)
			}
		}
	}
	if err := os.Mkdir("existing", 0755); err != nil {
		t.Fatal(err)
	}
	projectRun(t, "is a directory", "--cpp_out=partial", "--manifest_out=existing", src)
	if _, err := os.Stat("partial"); !os.IsNotExist(err) {
		t.Fatal("partial output")
	}
}
