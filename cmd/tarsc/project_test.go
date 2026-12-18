package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/compiler"
)

func projectFile(t *testing.T, root, name, data string) string {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	return file
}

func projectRead(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func projectRun(t *testing.T, wantError string, args ...string) {
	t.Helper()
	var log bytes.Buffer
	cli := NewCLI()
	cli.SetStdout(&log)
	cli.SetStderr(&log)
	status := cli.Run(append([]string{"--lang=en"}, args...))
	if (status == 0) != (wantError == "") || !strings.Contains(log.String(), wantError) {
		t.Fatalf("%v: exit %d, expected %q: %s", args, status, wantError, log.String())
	}
}

func TestHeaderOwnership(t *testing.T) {
	src := projectFile(t, t.TempDir(), "App.tars", "module App { struct Job {0 require int id;};};")
	for _, pair := range [][2]string{{"cpp", "c"}, {"c", "cpp"}} {
		out := t.TempDir()
		arg := func(i int) string { return "--" + pair[i] + "_out=" + out }
		projectRun(t, "", arg(0), src)
		header := filepath.Join(out, "App.h")
		before := projectRead(t, header)
		projectRun(t, "conflicting outputs", arg(1), src)
		if before != projectRead(t, header) {
			t.Fatal("overwrote earlier header")
		}
		// A pre-language-tag marker may be upgraded only by the matching generator.
		legacy := strings.Replace(before, " "+pair[0]+"\n", "\n", 1)
		projectFile(t, out, "App.h", legacy)
		projectRun(t, "conflicting outputs", arg(1), src)
		projectRun(t, "", arg(0), src)
		if projectRead(t, header) != before {
			t.Fatal("failed to upgrade the old marker")
		}
	}
}

func TestModuleConstants(t *testing.T) {
	root := t.TempDir()
	a := projectFile(t, root, "A.tars", "module Shop {const int SIZE=10;};")
	b := projectFile(t, root, "B.tars", "#include \"A.tars\"\nmodule Shop {const int LIMIT=SIZE;};")
	for lang, file := range map[string]string{"java": "shop/ShopConst.java", "kotlin": "shop/ShopConsts.kt"} {
		t.Run(lang, func(t *testing.T) {
			run := func(out, want string, files ...string) {
				t.Helper()
				projectRun(t, want, append([]string{"--" + lang + "_out=" + out}, files...)...)
			}
			for _, inputs := range [][]string{{a, b}, {b, a}} {
				out := t.TempDir()
				run(out, "", inputs...)
				path := filepath.Join(out, file)
				before := projectRead(t, path)
				if !strings.Contains(before, "LIMIT") || !strings.Contains(before, "SIZE") {
					t.Fatal(before)
				}
				run(out, "conflicting outputs", inputs[0])
				if projectRead(t, path) != before {
					t.Fatal("lost constants")
				}
				run(out, "", inputs[1], inputs[0])
				out = t.TempDir()
				run(out, "", inputs[0])
				path = filepath.Join(out, file)
				before = projectRead(t, path)
				run(out, "conflicting outputs", inputs[1])
				if projectRead(t, path) != before {
					t.Fatal("lost earlier constant")
				}
			}
		})
	}
}

func TestDescriptorNames(t *testing.T) {
	root := t.TempDir()
	a := projectFile(t, root, "account/Types.tars", "module Account {struct User {0 require int id;};};")
	b := projectFile(t, root, "order/Types.tars", "module Sales {struct Item {0 require string name;};};")
	entry := projectFile(t, root, "Entry.tars", "#include \"account/Types.tars\"\n#include \"order/Types.tars\"\nmodule Entry {struct Line {0 require Account::User buyer;1 require Sales::Item item;};};")
	file := filepath.Join(root, "entry.json")
	for _, inputs := range [][]string{{a, b, entry}, {entry, b, a}, {"-I", root, a, b, entry}} {
		projectRun(t, "", append([]string{"--descriptor_set_out=" + file, "--include_imports"}, inputs...)...)
		set, err := compiler.ReadDescriptorSetFile(file)
		if err != nil {
			t.Fatal(err)
		}
		pool, _, err := compiler.LoadFromDescriptorSet(set, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(set.Files) != 3 || pool.FindFile("account/Types.tars") == nil || pool.FindFile("order/Types.tars") == nil || len(pool.FindFile("Entry.tars").Dependencies) != 2 {
			t.Fatalf("wrong paths: %s", projectRead(t, file))
		}
		arg := "--descriptor_set_in=" + file
		projectRun(t, "ambiguous descriptor", arg, "--python_out="+t.TempDir(), "Types.tars")
		projectRun(t, "", arg, "--python_out="+t.TempDir(), "account/Types.tars")
		set.Files = append(set.Files, set.Files[0])
		if err := compiler.WriteDescriptorSetFile(file, set); err != nil {
			t.Fatal(err)
		}
		projectRun(t, "duplicate descriptor name", arg, "--python_out="+t.TempDir())
	}
}

func TestMergeIncludePriority(t *testing.T) {
	root := t.TempDir()
	common := projectFile(t, root, "common/Base.tars", "module M {const int CODE=99;};")
	projectFile(t, root, "order/Base.tars", "module M {const int CODE=21;};")
	input := projectFile(t, root, "order/Item.tars", "#include \"Base.tars\"\nmodule Shop { struct Item {0 optional int code=M::CODE;};};")
	inc := filepath.Dir(common)
	projectRun(t, "shadowing", "-I", inc, "--fatal_warnings", "--go_out="+root, input)
	for _, tc := range []struct {
		opts []string
		want string
	}{{nil, "21"}, {[]string{"-I", inc}, "99"}, {[]string{"-I" + inc}, "99"}} {
		out := t.TempDir()
		merged := filepath.Join(out, "All.tars")
		if err := merge(append([]string{"--out=" + merged, input}, tc.opts...), &bytes.Buffer{}, "en"); err != nil {
			t.Fatal(err)
		}
		projectRun(t, "", append([]string{"--go_out=" + out, input}, tc.opts...)...)
		projectRun(t, "", "--go_out="+out, merged)
		for _, name := range []string{"Item.go", "All.go"} {
			data := projectRead(t, filepath.Join(out, "shop", name))
			if !strings.Contains(data, "st.Code = "+tc.want) {
				t.Fatalf("wrong default in %s: %s", name, data)
			}
		}
	}
}

func TestDependencyTargets(t *testing.T) {
	root := t.TempDir()
	input := projectFile(t, root, "App.tars", "module App { struct Job {0 require int id;};};")
	service := projectFile(t, root, "Service.tars", "#include \"App.tars\"\nmodule App {struct Batch {0 require Job job;};};")
	out := filepath.Join(root, "gen $1 #")
	dep := filepath.Join(root, "app.d")
	projectRun(t, "", "--cpp_out="+out, "--dependency_out="+dep, input, service)
	rule := projectRead(t, dep)
	targets, _, ok := strings.Cut(rule, ": ")
	if !ok {
		t.Fatal(rule)
	}
	for _, file := range []string{"App.h", "Service.h"} {
		if !strings.Contains(targets, filepath.Join(root, `gen\ $$1\ \#`, file)) {
			t.Fatalf("missing escaped target %s in %s", file, rule)
		}
	}
}

func TestAmbiguousDependency(t *testing.T) {
	set := &compiler.FileDescriptorSet{Files: []*compiler.FileDescriptorData{
		{Name: "a/Types.tars"}, {Name: "b/Types.tars"},
		{Name: "Entry.tars", Dependencies: []string{"Types.tars"}},
	}}
	if _, _, err := compiler.LoadFromDescriptorSet(set, nil); err == nil || !strings.Contains(err.Error(), "ambiguous dependency") {
		t.Fatalf("expected ambiguous dependency, got %v", err)
	}
	set.Files[2].Dependencies = []string{"b/Types.tars"}
	if _, _, err := compiler.LoadFromDescriptorSet(set, nil); err != nil {
		t.Fatal(err)
	}
}

func TestMultipleDescriptorSets(t *testing.T) {
	root := t.TempDir()
	var paths []string
	for _, model := range []string{"First", "Second"} {
		input := projectFile(t, root, model+"/Types.tars", "module App {struct "+model+" {0 require int id;};};")
		path := filepath.Join(root, model+".json")
		projectRun(t, "", "--descriptor_set_out="+path, input)
		paths = append(paths, path)
	}
	run := func(other, want string) {
		t.Helper()
		projectRun(t, want, "--descriptor_set_in="+paths[0]+string(os.PathListSeparator)+other, "--python_out="+t.TempDir())
	}
	run(paths[0], "")
	run(paths[1], "duplicate descriptor name")
}
