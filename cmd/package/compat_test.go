package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/internal/distribution"
)

func TestCompatRelease(t *testing.T) {
	dir := t.TempDir()
	if err := packageCompat(dir); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	data := read("tarsc-compat.tar.gz")
	if string(read("tarsc-compat.sha256")) != distribution.Sum(data)+"  tarsc-compat.tar.gz\n" {
		t.Fatal("wrong checksum")
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	files := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if !fs.ValidPath(h.Name) || h.Typeflag != tar.TypeReg || files[h.Name] || h.Size == 0 {
			t.Fatalf("invalid entry %q", h.Name)
		}
		if strings.HasPrefix(h.Name, "cpp/tars2") && !strings.HasPrefix(h.Name, "cpp/tars2case/") {
			t.Fatalf("retired C++ generator in archive: %s", h.Name)
		}
		files[h.Name] = true
	}
	for _, name := range []string{
		"CMakeLists.txt",
		"LICENSE",
		"tarsgrammar/tars.l",
		"tarsgrammar/tars.y",
		"tarsgrammar/prebuilt/tars.lex.cpp",
		"tarsgrammar/prebuilt/tars.tab.cpp",
		"tarsgrammar/prebuilt/tars.tab.hpp",
		"tarsparse/parse.cpp",
		"pb2tarscpp/CppPlugin.cpp",
		"tars2case/main.cpp",
	} {
		if !files["cpp/"+name] {
			t.Errorf("missing %s", name)
		}
	}
}
