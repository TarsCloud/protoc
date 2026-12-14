package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParserUsesInputWithoutDiskRead(t *testing.T) {
	idl := `module VirtualOnly {
    struct Ping {
        0 require int seq;
    };
};`
	// Pass a non-existent path; Parse() must use `idl` directly and not touch disk.
	p := NewParser(idl, "/definitely/does/not/exist/ping.tars", nil)
	doc, err := p.Parse()
	if err != nil {
		t.Fatalf("Parse() failed when input was provided directly: %v", err)
	}
	if len(doc.Namespaces) != 1 || doc.Namespaces[0].Name != "VirtualOnly" {
		t.Fatalf("unexpected parsed document: %+v", doc)
	}
}

func TestParserSpansAndDocComments(t *testing.T) {
	idl := `// File banner

// Namespace doc
module DocTest {
    // Status enum doc
    enum Status {
        // OK doc
        OK = 0, // ok trailing
        ERR = 1 // err trailing
    };

    // Constant doc
    const int MAX_N = 10; // max trailing

    /**
     * Item struct doc
     */
    struct Item {
        // id field doc
        0 require int id; // id trailing
        1 optional Status status = OK;
    };

    key[Item, id]; // key trailing

    // Service doc
    interface Svc {
        // Echo op doc
        int echo(Item req, out Item rsp); // echo trailing
    };
};
`
	p := NewParser(idl, "doc.tars", nil)
	doc, err := p.Parse()
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if doc.LeadingComments != "File banner" {
		t.Errorf("Document.LeadingComments = %q, want %q", doc.LeadingComments, "File banner")
	}
	ns := doc.Namespaces[0]
	if ns.LeadingComments != "Namespace doc" {
		t.Errorf("Namespace.LeadingComments = %q", ns.LeadingComments)
	}
	if !ns.Span.IsValid() || ns.Span.File != "doc.tars" || ns.Span.StartLine != 4 {
		t.Errorf("unexpected Namespace.Span: %+v", ns.Span)
	}

	en := ns.Enums[0]
	if en.LeadingComments != "Status enum doc" {
		t.Errorf("Enum.LeadingComments = %q", en.LeadingComments)
	}
	if en.Members[0].LeadingComments != "OK doc" || en.Members[0].TrailingComments != "ok trailing" {
		t.Errorf("EnumMember[0] comments = (%q, %q)", en.Members[0].LeadingComments, en.Members[0].TrailingComments)
	}
	if en.Members[1].TrailingComments != "err trailing" {
		t.Errorf("EnumMember[1] trailing = %q", en.Members[1].TrailingComments)
	}

	c := ns.Consts[0]
	if c.LeadingComments != "Constant doc" || c.TrailingComments != "max trailing" {
		t.Errorf("Const comments = (%q, %q)", c.LeadingComments, c.TrailingComments)
	}

	st := ns.Structs[0]
	if st.LeadingComments != "Item struct doc" || !st.Span.IsValid() {
		t.Errorf("Struct comments/span = %q / %+v", st.LeadingComments, st.Span)
	}
	if st.Fields[0].LeadingComments != "id field doc" || st.Fields[0].TrailingComments != "id trailing" {
		t.Errorf("Field[0] comments = (%q, %q)", st.Fields[0].LeadingComments, st.Fields[0].TrailingComments)
	}

	if len(ns.KeyDecls) != 1 || ns.KeyDecls[0].StructName != "Item" || ns.KeyDecls[0].TrailingComments != "key trailing" {
		t.Errorf("unexpected KeyDecls: %+v", ns.KeyDecls)
	}

	iface := ns.Interfaces[0]
	if iface.LeadingComments != "Service doc" {
		t.Errorf("Interface.LeadingComments = %q", iface.LeadingComments)
	}
	op := iface.Operations[0]
	if op.LeadingComments != "Echo op doc" || op.TrailingComments != "echo trailing" {
		t.Errorf("Operation comments = (%q, %q)", op.LeadingComments, op.TrailingComments)
	}
}

func TestSourceTreeDiskAndMemory(t *testing.T) {
	root1 := t.TempDir()
	root2 := t.TempDir()
	commonDir := filepath.Join(root1, "shared")
	if err := os.MkdirAll(commonDir, 0755); err != nil {
		t.Fatal(err)
	}

	commonFile := filepath.Join(commonDir, "base.tars")
	if err := os.WriteFile(commonFile, []byte("module Base { struct B { 0 require int x; }; };"), 0644); err != nil {
		t.Fatal(err)
	}
	shadowFile := filepath.Join(root2, "base.tars")
	if err := os.WriteFile(shadowFile, []byte("module Shadow { struct B { 0 require int x; }; };"), 0644); err != nil {
		t.Fatal(err)
	}

	dst := NewDiskSourceTree()
	dst.MapPath("vcommon", commonDir)
	dst.MapPath("", root1)
	dst.MapPath("vcommon", root2)

	// Virtual -> Disk
	diskPath, ok := dst.VirtualFileToDiskFile("vcommon/base.tars")
	if !ok || filepath.Base(diskPath) != "base.tars" {
		t.Fatalf("VirtualFileToDiskFile failed: ok=%v path=%q err=%s", ok, diskPath, dst.LastError())
	}

	// Reject path traversal
	if _, ok := dst.VirtualFileToDiskFile("../etc/passwd"); ok {
		t.Fatalf("expected '..' virtual path to be rejected")
	}

	// Disk -> Virtual + Shadowing detection
	vp, shadow, ok := dst.DiskFileToVirtualFile(shadowFile)
	if !ok || vp != "vcommon/base.tars" || shadow == "" {
		t.Fatalf("DiskFileToVirtualFile shadowing check failed: vp=%q shadow=%q ok=%v", vp, shadow, ok)
	}

	// MemorySourceTree with Parser
	mem := NewMemorySourceTree(map[string]string{
		"common/meta.tars": `module MetaNs { struct Meta { 0 require string traceId; }; };`,
		"app.tars": `#include "common/meta.tars"
module AppNs {
    struct Req {
        0 require MetaNs::Meta meta;
    };
};`,
	})

	p := NewParserWithSourceTree(mem, "app.tars")
	doc, err := p.Parse()
	if err != nil {
		t.Fatalf("Parse with MemorySourceTree failed: %v", err)
	}
	if len(doc.IncludedNamespaces) != 1 || doc.IncludedNamespaces[0].Name != "MetaNs" {
		t.Fatalf("expected IncludedNamespaces=[MetaNs], got %+v", doc.IncludedNamespaces)
	}
}

func TestIncludeCycleDetectionAndDiamondDedup(t *testing.T) {
	t.Run("direct and indirect cycles", func(t *testing.T) {
		mem := NewMemorySourceTree(map[string]string{
			"a.tars": `#include "b.tars"
module A { struct SA { 0 require int x; }; };`,
			"b.tars": `#include "c.tars"
module B { struct SB { 0 require int x; }; };`,
			"c.tars": `#include "a.tars"
module C { struct SC { 0 require int x; }; };`,
		})
		p := NewParserWithSourceTree(mem, "a.tars")
		_, err := p.Parse()
		if err == nil {
			t.Fatal("expected circular #include error, got nil")
		}
		if !strings.Contains(err.Error(), "circular #include") {
			t.Errorf("expected circular #include message, got: %v", err)
		}
	})

	t.Run("self include cycle", func(t *testing.T) {
		mem := NewMemorySourceTree(map[string]string{
			"self.tars": `#include "self.tars"
module Self { struct S { 0 require int x; }; };`,
		})
		p := NewParserWithSourceTree(mem, "self.tars")
		_, err := p.Parse()
		if err == nil || !strings.Contains(err.Error(), "circular #include") {
			t.Fatalf("expected self-include cycle error, got: %v", err)
		}
	})

	t.Run("diamond include deduplicates namespaces", func(t *testing.T) {
		mem := NewMemorySourceTree(map[string]string{
			"d.tars": `module D { struct SD { 0 require int id; }; };`,
			"b.tars": `#include "d.tars"
module B { struct SB { 0 require D::SD d; }; };`,
			"c.tars": `#include "d.tars"
module C { struct SC { 0 require D::SD d; }; };`,
			"main.tars": `#include "b.tars"
#include "c.tars"
module Main {
    struct Top {
        0 require B::SB b;
        1 require C::SC c;
    };
};`,
		})
		p := NewParserWithSourceTree(mem, "main.tars")
		doc, err := p.Parse()
		if err != nil {
			t.Fatalf("diamond include should succeed, got: %v", err)
		}
		dCount := 0
		for _, ns := range doc.IncludedNamespaces {
			if ns.Name == "D" {
				dCount++
			}
		}
		if dCount != 1 {
			t.Errorf("expected namespace D exactly once in IncludedNamespaces, got %d", dCount)
		}
	})
}

func TestIncludeMissingAndChildErrors(t *testing.T) {
	t.Run("missing include reports error in Parse", func(t *testing.T) {
		idl := `#include "does_not_exist.tars"
module M { struct S { 0 require int x; }; };`
		p := NewParser(idl, "main.tars", nil)
		_, err := p.Parse()
		if err == nil || !strings.Contains(err.Error(), "does_not_exist.tars") {
			t.Fatalf("expected missing include error, got: %v", err)
		}
	})

	t.Run("child parse error is propagated", func(t *testing.T) {
		mem := NewMemorySourceTree(map[string]string{
			"broken.tars": `module Broken { struct Bad { 0 require ???; }; };`,
			"main.tars": `#include "broken.tars"
module Main { struct Good { 0 require int x; }; };`,
		})
		p := NewParserWithSourceTree(mem, "main.tars")
		_, err := p.Parse()
		if err == nil {
			t.Fatal("expected child parse error to propagate, got nil")
		}
		if !strings.Contains(err.Error(), "broken.tars") {
			t.Errorf("expected error to mention broken.tars, got: %v", err)
		}
	})

	t.Run("non-strict missing include emits warning", func(t *testing.T) {
		idl := `#include "missing.tars"
module M { struct S { 0 require int x; }; };`
		p := NewParser(idl, "main.tars", nil)
		p.SetStrictIncludes(false)
		_, err := p.Parse()
		if err != nil {
			t.Fatalf("unexpected error with strictIncludes=false: %v", err)
		}
		if len(p.Warnings()) != 1 {
			t.Fatalf("expected 1 warning, got %d", len(p.Warnings()))
		}
	})
}

func TestMultiErrorCollection(t *testing.T) {
	idl := `module MultiErr {
    struct Bad1 {
        0 badqual int a;
        1 require int b;
        badtag require string c;
    };
    struct Bad2 {
        0 require int ok;
        1 missingqual string oops;
    };
};`
	collector := NewListErrorCollector()
	p := NewParser(idl, "multi.tars", nil)
	p.SetErrorCollector(collector)
	_, err := p.Parse()
	if err == nil {
		t.Fatal("expected parse errors, got nil")
	}
	if len(collector.Errors()) < 3 {
		t.Errorf("expected at least 3 collected errors in one pass, got %d: %v", len(collector.Errors()), err)
	}

	// Verify fatalWarnings behavior on ListErrorCollector
	wc := NewListErrorCollector()
	wc.AddWarning("a.tars", 1, 1, "minor warning")
	if wc.Err() != nil {
		t.Errorf("expected nil Err() for warning-only collector")
	}
	if wc.ErrWithFatalWarnings(true) == nil {
		t.Errorf("expected non-nil error when fatalWarnings=true")
	}
}
