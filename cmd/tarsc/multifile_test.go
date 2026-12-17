package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Each invocation creates a new context. An earlier artifact must survive a
// different input with the same basename, including in a different directory.
func TestIncrementalSourceOwnership(t *testing.T) {
	root := t.TempDir()
	input := func(dir, model string) string {
		path := filepath.Join(root, dir, "Types.tars")
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("module App { struct "+model+" { 0 require int id; }; };"), 0644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	first, other := input("a", "First"), input("b", "Second")
	for _, tc := range []struct{ lang, options, file string }{
		{"go", "", "app/Types.go"}, {"python", "", "App/Types.py"}, {"python", "layout=flat:", "Types.py"},
		{"swift", "models_only,namespaced:", "App/App_TypesTypes.swift"}, {"objc", "models_only:", "AppTypes.h"},
		{"rust", "", "Types.rs"}, {"cpp", "", "Types.h"}, {"c", "", "Types.c"}, {"csharp", "", "App/Types.cs"},
		{"php", "", "App/Types.php"}, {"node", "runtime=tars:", "TypesTars.js"}, {"typescript", "runtime=tars:", "TypesTars.ts"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			out := t.TempDir()
			run := func(files ...string) int {
				return NewCLI().Run(append([]string{"--" + tc.lang + "_out=" + tc.options + out}, files...))
			}
			read := func() []byte {
				data, err := os.ReadFile(filepath.Join(out, tc.file))
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			if run(first, other) == 0 {
				t.Fatal("accepted conflicting sources in one invocation")
			}
			if run(first) != 0 {
				t.Fatal("initial generation failed")
			}
			before := read()
			if run(other) == 0 || !bytes.Equal(read(), before) {
				t.Fatal("cross-source overwrite")
			}
			input("a", "Updated")
			if run(first) != 0 || !bytes.Contains(read(), []byte("Updated")) {
				t.Fatal("same-source edit rejected")
			}
			input("a", "First")
		})
	}
}
