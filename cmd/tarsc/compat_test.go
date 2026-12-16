package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCompatibility(t *testing.T) {
	for _, tt := range []struct {
		name       string
		args, want []string
	}{
		{"tars2cpp", []string{"Hello.tars", "--dir=C:\\my gen", "--include=a;b", "--with-tars"}, []string{"-I", "a;b", "--cpp_out=C:\\my gen", "--", "Hello.tars"}},
		{"tarsc", []string{"--compat=tars2go", "-outdir", "gen", "-module=org", "f.tars"}, []string{"--go_opt=compat=tars2go", "--go_opt=module=org/gen", "--go_out=gen", "--", "f.tars"}},
		{"tars2py", []string{"x.tars"}, []string{"--python_opt=layout=flat", "--python_out=.", "--", "x.tars"}},
		{"tars2go", []string{"-I", "pkg", "f.tars"}, []string{"--go_opt=compat=tars2go", "--go_opt=imports=pkg", "--go_out=.", "--", "f.tars"}},
		{"tars2cpp", []string{"--dir"}, nil},
		{"tars2node", []string{"--client", "--ts", "x.tars"}, []string{"--node_opt=client=true", "--node_opt=ts=true", "--node_opt=compat=tars2node", "--node_out=.", "--", "x.tars"}},
		{"tarsc", []string{"--compat=invalid"}, nil},
		{"tars2cpp", []string{"--compat=tars2go"}, nil},
	} {
		got, err := compatArgs(tt.name, tt.args)
		if (tt.want == nil) != (err != nil) || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s %q: got %q, %v", tt.name, tt.args, got, err)
		}
	}
}

func TestManifestAndConflicts(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "file.tars")
	input := []byte("module A { struct One { 0 require int id; }; };")
	if err := os.WriteFile(src, input, 0644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "a dir")
	archive := filepath.Join(root, "z.jar")
	header := filepath.Join(out, "file.h")
	manifest := filepath.Join(root, "files.json")
	args := []string{"--java_out=" + archive, "--cpp_out=" + out, src}
	if NewCLI().Run(append(args, "--manifest_out", manifest)) != 0 {
		t.Fatal("generation failed")
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Version string
		Files   []string
	}
	if err := json.Unmarshal(data, &result); err != nil || result.Version != Version || !reflect.DeepEqual(result.Files, []string{header, archive}) {
		t.Fatalf("bad manifest %s: %v", data, err)
	}
	for _, dest := range []string{src, header, archive} {
		if NewCLI().Run(append(args, "--manifest_out="+dest)) == 0 {
			t.Fatal("accepted conflicting destination", dest)
		}
	}
	if data, err := os.ReadFile(src); err != nil || !reflect.DeepEqual(data, input) {
		t.Fatal("input changed")
	}
}

func TestSameBasename(t *testing.T) {
	root := t.TempDir()
	args := []string{"--cpp_out=" + root}
	for _, name := range []string{"A", "B"} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
		src := filepath.Join(dir, "same.tars")
		if err := os.WriteFile(src, []byte("module "+name+" { struct One { 0 require int id; }; };"), 0644); err != nil {
			t.Fatal(err)
		}
		args = append(args, src)
	}
	if NewCLI().Run(args) == 0 {
		t.Fatal("silently overwrote conflicting header")
	}
	if _, err := os.Stat(filepath.Join(root, "same.h")); !os.IsNotExist(err) {
		t.Fatal("partial output")
	}
}

func TestRetiredToolOptions(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Example.tars")
	if err := os.WriteFile(src, []byte("module A { struct One { 0 optional int id; }; interface Echo { int get(); }; };"), 0644); err != nil {
		t.Fatal(err)
	}
	gen := func(tool, file string, argv ...string) string {
		args, err := compatArgs(tool, append(argv, "--dir="+dir, src))
		if err != nil || NewCLI().Run(args) != 0 {
			t.Fatalf("%v %v", args, err)
		}
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	code := gen("tars2cpp", "Example.h", "--os", "--unjson", "--without-trace", "--check-default=false")
	for _, s := range []string{"EchoPrx", "TarsJson", "writeToJson", "if (id !="} {
		if strings.Contains(code, s) {
			t.Error(s)
		}
	}
	js := gen("tars2node", "ExampleProxy.js", "--client", "--rpc-path=custom/rpc", "--stream-path=custom/stream")
	for _, s := range []string{`require("custom/rpc")`, `require("custom/stream")`} {
		if !strings.Contains(js, s) {
			t.Error(s)
		}
	}
}
