package compiler

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/parser"
)

func TestDescriptorIdentifiersBeforeConversion(t *testing.T) {
	const source = "module Demo { const int Limit = 4; enum State { Ready }; " +
		"struct Item { 0 require int id; 1 optional State state = Ready; }; key[Item,id]; " +
		"interface Store { Item get(map<string, vector<Demo::Item>> items); }; };"
	tree := parser.NewMemorySourceTree(map[string]string{"model.tars": source})
	pool, primary, err := NewImporter(tree, nil).Import("model.tars")
	if err != nil {
		t.Fatal(err)
	}
	data, err := MarshalDescriptorSetJSON(pool.BuildFileDescriptorSet(primary, true, true))
	if err != nil {
		t.Fatal(err)
	}
	set, err := UnmarshalDescriptorSetJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadFromDescriptorSet(set, nil); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*NamespaceDescriptorData){
		"namespace":        func(n *NamespaceDescriptorData) { n.Name = "../invalid" },
		"constant":         func(n *NamespaceDescriptorData) { n.Consts[0].Name = "a b" },
		"enum":             func(n *NamespaceDescriptorData) { n.Enums[0].Name = "2" },
		"enum SID":         func(n *NamespaceDescriptorData) { n.Enums[0].SID = "Other::State" },
		"member":           func(n *NamespaceDescriptorData) { n.Enums[0].Members[0].Name = "A;" },
		"struct":           func(n *NamespaceDescriptorData) { n.Structs[0].Name = "bad/name" },
		"struct SID":       func(n *NamespaceDescriptorData) { n.Structs[0].SID = "Demo::Bad\n" },
		"field":            func(n *NamespaceDescriptorData) { n.Structs[0].Fields[0].Name = "module" },
		"keys":             func(n *NamespaceDescriptorData) { n.Structs[0].Keys = []string{"x.y"} },
		"key type":         func(n *NamespaceDescriptorData) { n.KeyDecls[0].StructName = "Demo::::Item" },
		"key field":        func(n *NamespaceDescriptorData) { n.KeyDecls[0].Fields[0] = "id\t" },
		"interface":        func(n *NamespaceDescriptorData) { n.Interfaces[0].Name = "a\\b" },
		"operation":        func(n *NamespaceDescriptorData) { n.Interfaces[0].Operations[0].Name = "f()" },
		"parameter":        func(n *NamespaceDescriptorData) { n.Interfaces[0].Operations[0].Params[0].Name = "a,b" },
		"custom type":      func(n *NamespaceDescriptorData) { n.Interfaces[0].Operations[0].ReturnType.CustomName = "bad()" },
		"custom namespace": func(n *NamespaceDescriptorData) { n.Structs[0].Fields[1].Type.CustomNamespace = "a/" },
		"nested type": func(n *NamespaceDescriptorData) {
			n.Interfaces[0].Operations[0].Params[0].Type.ValueType.ElementType.CustomTypeName = "x.y"
		},
		"resolved SID":    func(n *NamespaceDescriptorData) { n.Structs[0].Fields[1].Type.ResolvedSID = "Demo::State;" },
		"unknown builtin": func(n *NamespaceDescriptorData) { n.Consts[0].Type.Builtin = "unknown" },
		"missing type":    func(n *NamespaceDescriptorData) { n.Structs[0].Fields[0].Type = nil },
		"null field":      func(n *NamespaceDescriptorData) { n.Structs[0].Fields[0] = nil },
		"empty literal":   func(n *NamespaceDescriptorData) { n.Consts[0].Value = "" },
	} {
		t.Run(name, func(t *testing.T) {
			var copy FileDescriptorSet
			if err := json.Unmarshal(data, &copy); err != nil {
				t.Fatal(err)
			}
			mutate(copy.Files[0].Namespaces[0])
			raw, err := json.Marshal(copy)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := UnmarshalDescriptorSetJSON(raw); err == nil {
				t.Fatal("accepted malformed JSON descriptor")
			}
			if _, _, err := LoadFromDescriptorSet(&copy, nil); err == nil {
				t.Fatal("accepted malformed in-memory descriptor")
			}
			if DescriptorDataToDocument(copy.Files[0]) != nil {
				t.Fatal("built AST from malformed descriptor")
			}
		})
	}
}

func TestMakeRuleKeepsDescriptorTarget(t *testing.T) {
	data, err := dependencyRule([]string{"service.json"}, []string{"service.tars"})
	if err != nil || !strings.HasPrefix(string(data), "service.json:") {
		t.Fatalf("expected an unmodified descriptor target, got %q, %v", data, err)
	}
}

func TestMakeRuleWindowsShortName(t *testing.T) {
	name := filepath.FromSlash("Users/RUNNER~1/locale test/Example.tars")
	want := "Users/RUNNER~1/locale\\ test/Example.tars"
	if filepath.Separator == '\\' {
		name = "C:\\" + name
		want = "C\\:/" + want
	}
	if got, err := makePath(name); err != nil || got != want {
		t.Fatalf("unexpected short path: %q, %v", got, err)
	}
}

func TestMakeRulePaths(t *testing.T) {
	for _, name := range []string{"", "a\nb", "a\rb", "a\tb", "a\x00b", "a\x1fb", "a\x7fb", "a;b", "a:b", "a=b", "a|b", "a%b", "a*b", "a?b", "a[b]", "a(b)", "a&b", "~home"} {
		if _, err := dependencyRule([]string{name}, []string{"in.tars"}); err == nil {
			t.Errorf("accepted Make target %q", name)
		}
		if _, err := dependencyRule([]string{"out.h"}, []string{name}); err == nil {
			t.Errorf("accepted Make prerequisite %q", name)
		}
	}
	data, err := dependencyRule([]string{"include", "gen/$ #.h"}, []string{"资料/in #$.tars"})
	if err != nil || string(data) != "./include gen/$$\\ \\#.h: \\\n  资料/in\\ \\#$$.tars\n" {
		t.Fatalf("unexpected escaping: %q, %v", data, err)
	}
}

func TestIncludeControlCharacters(t *testing.T) {
	for _, control := range []string{"\\n", "\\r", "\\t", "\x00", "\x1f", "\x7f", "\u0085", "\u2028"} {
		p := parser.NewParser("#include \"a"+control+"b.tars\"\nmodule M {};", "m.tars", nil)
		p.SetSkipIncludeLoads(true)
		if _, err := p.Parse(); err == nil {
			t.Fatalf("accepted control %q without loading dependencies", control)
		}
	}
}

func TestSymlinkedDestinations(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	link := filepath.Join(root, "link")
	if err := os.Symlink(other, link); err != nil {
		t.Skip(err)
	}
	ctx := NewGeneratorContext(false)
	if err := ctx.WriteFile("link/sub/file.h", []byte("data")); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{root, link, filepath.Join(link, "sub"), filepath.Join(link, "out.zip"), filepath.Join(link, "sub", "out.jar")} {
		if err := ctx.Flush(target); err == nil {
			t.Errorf("followed link in %q", target)
		}
	}
	if entries, err := os.ReadDir(other); err != nil || len(entries) != 0 {
		t.Fatalf("modified outside directory: %v, %v", entries, err)
	}
	dest := filepath.Join(other, "original")
	if err := os.WriteFile(dest, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"file.h", "out.zip", "out.jar"} {
		target := filepath.Join(root, name)
		if err := os.Symlink(dest, target); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, ".h") {
			ctx = NewGeneratorContext(false)
			if err := ctx.WriteFile(name, nil); err != nil {
				t.Fatal(err)
			}
			target = root
		}
		if err := ctx.Flush(target); err == nil {
			t.Fatalf("accepted final link %q", name)
		}
		if _, err := os.Readlink(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != "keep" {
		t.Fatalf("modified outside file: %s, %v", data, err)
	}
}

func TestLegacyAdapterRejectsStagedLink(t *testing.T) {
	ctx := NewGeneratorContext(false)
	source := filepath.Join(t.TempDir(), "unrelated")
	if err := os.WriteFile(source, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	err := RunDirGeneratorIntoContext(ctx, func(dir string) error {
		if err := os.Symlink(source, filepath.Join(dir, "linked")); err != nil {
			t.Skip(err)
		}
		return nil
	})
	if err == nil || ctx.FileCount() != 0 {
		t.Fatal("ingested a non-regular staged file")
	}
}
