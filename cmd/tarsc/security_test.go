package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestRejectUnsafeMakeRuleBeforePublishing(t *testing.T) {
	root := t.TempDir()
	input := projectFile(t, root, "Item.tars", localTypes)
	out := filepath.Join(root, "gen;invalid")
	dep := projectFile(t, root, "out.d", "previous")
	projectRun(t, "cannot represent path", "--dependency_out="+dep, "--cpp_out="+out, input)
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("partial output %q: %v", out, err)
	}
	if got := projectRead(t, dep); got != "previous" {
		t.Fatalf("unexpected dependency contents: %q", got)
	}
}

func TestRejectInvalidDescriptorBeforeGeneration(t *testing.T) {
	root := t.TempDir()
	ds := projectFile(t, root, "bad.json", "{\"file\":[{\"name\":\"A.tars\",\"namespaces\":[{\"name\":\"../invalid\"}]}]}")
	for _, lang := range []string{"node", "typescript", "java", "objc", "swift", "csharp"} {
		out := filepath.Join(root, lang)
		projectRun(t, "invalid descriptor namespace", "--descriptor_set_in="+ds, "--"+lang+"_out="+out)
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatalf("unexpected output %q: %v", out, err)
		}
	}
}

func TestRefuseLinkedAuxiliaryOutputs(t *testing.T) {
	root := t.TempDir()
	in := projectFile(t, root, "Echo.tars", "module Test { interface Echo { int call(int id); }; };")
	target := projectFile(t, t.TempDir(), "existing", "keep")
	link := filepath.Join(root, "call.case")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if err := merge([]string{"--out=" + link, in}, io.Discard, "en"); err == nil {
		t.Fatal("merge accepted link")
	}
	if err := generateCases([]string{"--dir=" + root, in}, io.Discard, "en"); err == nil {
		t.Fatal("case generator accepted link")
	}
	for _, kind := range []string{"manifest", "descriptor_set", "dependency"} {
		projectRun(t, "unsafe output file", "--cpp_out="+root, "--"+kind+"_out="+link, in)
	}
	if got := projectRead(t, target); got != "keep" {
		t.Fatalf("modified link target: %q", got)
	}
	if _, err := os.Readlink(link); err != nil {
		t.Fatal(err)
	}
}
