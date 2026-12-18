package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestMerge(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	base := write("base.tars", "// shared\n")
	write("a/model.tars", "#include \"../base.tars\"\n// A\n")
	write("b/model.tars", "#include \"../base.tars\"\n// B\n")
	input := write("root.tars", "#include \"a/model.tars\"\n#include \"b/model.tars\"\n// root")
	var buf bytes.Buffer
	if err := merge([]string{input, base}, &buf, "en"); err != nil || buf.String() != "// shared\r\n// A\r\n// B\r\n// root\r\n" {
		t.Fatalf("%v %q", err, buf.String())
	}
	inline := write("inline.tars", `#include "base.tars" module B { struct Two { 0 require int count; }; };`)
	buf.Reset()
	if err := merge([]string{inline}, &buf, "en"); err != nil || !bytes.Contains(buf.Bytes(), []byte("struct Two")) || bytes.Contains(buf.Bytes(), []byte("#include")) {
		t.Fatalf("inline include: %v %q", err, buf.String())
	}
	if err := merge([]string{"--out=" + base, input}, &buf, "en"); err == nil {
		t.Fatal("overwrote input")
	}
	write("base.tars", "#include \"root.tars\"\n")
	if err := merge([]string{input}, &buf, "en"); err == nil {
		t.Fatal("accepted cycle")
	}
}
