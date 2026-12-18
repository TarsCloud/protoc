package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableOutputPlan(t *testing.T) {
	root := t.TempDir()
	enterProject(t, root)
	first := projectFile(t, root, "a/URLTypes.tars", localTypes)
	second := projectFile(t, root, "b/UrlTypes.tars", strings.Replace(localTypes, "Local", "Other", 1))
	absent := func(name string) {
		t.Helper()
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("unexpected partial output %q: %v", name, err)
		}
	}
	for _, target := range []string{"gen", "gen.zip", "gen.jar"} {
		projectRun(t, "conflicting outputs", "--cpp_out="+target, "--manifest_out=manifest.json", first, second)
		absent(target)
		absent("manifest.json")
	}
	for _, kind := range []string{"manifest", "dependency", "descriptor_set"} {
		projectRun(t, "output path conflict", "--cpp_out=gen", "--"+kind+"_out=GEN/urltypes.h", first)
		absent("gen")
	}
	projectRun(t, "output path conflict", "--cpp_out=gen.zip", "--manifest_out=GEN.ZIP", first)
	absent("gen.zip")
	projectRun(t, "output path conflict", "--descriptor_set_out=schema.json", "--dependency_out=SCHEMA.json", first)
	absent("schema.json")
	projectRun(t, "output path conflict", "--cpp_out=out", "--c_out=OUT", first)
	absent("out")
	projectRun(t, "", "--cpp_out=valid.zip", "--manifest_out=files.json", first)
	archive, err := zip.OpenReader("valid.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if len(archive.File) != 1 || archive.File[0].Name != "URLTypes.h" {
		t.Fatal("incorrect archive entries")
	}
	if err := os.Symlink(root, "alias"); err != nil {
		t.Skip(err)
	}
	projectRun(t, "output path conflict", "--cpp_out=new", "--manifest_out=alias/new/URLTypes.h", first)
	absent("new")
}

func TestTargetNameValidation(t *testing.T) {
	root := t.TempDir()
	enterProject(t, root)
	for _, name := range []string{"Main", "Type", "Func"} {
		src := projectFile(t, root, "Model.tars", strings.Replace(localTypes, "Local", name, 1))
		projectRun(t, "unusable package", "--go_out=go", src)
	}
	projectFile(t, root, "class.tars", localTypes)
	use := projectFile(t, root, "Use.tars", "#include \"class.tars\"\nmodule Shop {struct Invoice {0 require Local::Item item;};};")
	projectRun(t, "Python keyword", "--python_out=py", use)
	projectRun(t, "", "--descriptor_set_out=use.json", "--include_imports", use)
	projectRun(t, "Python keyword", "--descriptor_set_in=use.json", "--python_out=py", "Use.tars")
	projectRun(t, "Python keyword", "--python_out=import_prefix=shop.class:py", "Model.tars")
	for _, decl := range []string{
		"struct Record {0 require int buyerId;1 require int buyer_id;};",
		"interface API {int getURL(); int getUrl();};",
		"interface API {int read(int buyerId,int buyer_id);};",
	} {
		src := projectFile(t, root, "Fields.tars", "module Shop {"+decl+"};")
		projectRun(t, "both map to", "--rust_out=rs", src)
	}
	first := projectFile(t, root, "a/HTTPClient.tars", localTypes)
	second := projectFile(t, root, "b/HttpClient.tars", strings.Replace(localTypes, "Local", "Other", 1))
	projectRun(t, "http_client", "--rust_out=rs", first, second)
	projectRun(t, "", "--descriptor_set_out=both.json", first, second)
	projectRun(t, "http_client", "--descriptor_set_in=both.json", "--rust_out=rs")
	projectRun(t, "", "--descriptor_set_in=both.json", "--rust_out=rs", "HTTPClient.tars")
	if !strings.Contains(projectRead(t, "rs/HTTPClient.rs"), "// tarsc rust module: http_client\n") {
		t.Fatal("missing Rust module spelling")
	}
}

func TestDisambiguatedSourceLocations(t *testing.T) {
	root := t.TempDir()
	enterProject(t, root)
	for _, team := range []string{"Shop", "Bank"} {
		projectFile(t, root, team+"/Types.tars", "module "+team+` {
            const int LIMIT = 7;
            enum State { READY = 1 };
            struct Entry {0 require int id;};
            key[Entry, id];
            interface API {int query(int id, out Entry entry);};
        };`)
	}
	projectRun(t, "", "--include_source_info", "--descriptor_set_out=source.json", "Shop/Types.tars", "Bank/Types.tars")
	projectRun(t, "", "--include_source_info", "--descriptor_set_in=source.json", "--descriptor_set_out=replay.json")
	for _, name := range []string{"source.json", "replay.json"} {
		var set struct{ File []map[string]any }
		if err := json.Unmarshal([]byte(projectRead(t, name)), &set); err != nil {
			t.Fatal(err)
		}
		if len(set.File) != 2 {
			t.Fatal("missing descriptor")
		}
		for _, file := range set.File {
			want := file["name"].(string)
			if want != "Shop/Types.tars" && want != "Bank/Types.tars" {
				t.Fatal(want)
			}
			count := 0
			var visit func(any)
			visit = func(v any) {
				switch x := v.(type) {
				case map[string]any:
					if span, ok := x["span"].(map[string]any); ok {
						count++
						if span["file"] != want {
							t.Fatalf("%s: %s contains %v", name, want, span)
						}
					}
					for _, child := range x {
						visit(child)
					}
				case []any:
					for _, child := range x {
						visit(child)
					}
				}
			}
			visit(file)
			if count < 10 {
				t.Fatalf("missing locations for %s in %s: %d", want, name, count)
			}
		}
	}
	enterProject(t, filepath.Join(root, "Shop"))
	projectRun(t, "", "--include_source_info", "--descriptor_set_out=../other.json", "Types.tars", "../Bank/Types.tars")
	if projectRead(t, "../source.json") != projectRead(t, "../other.json") {
		t.Fatal("source info depends on cwd")
	}
}
