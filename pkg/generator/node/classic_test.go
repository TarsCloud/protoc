package node

import (
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/compiler"
	"github.com/TarsCloud/protoc/pkg/parser"
)

func TestScalarFieldModes(t *testing.T) {
	const src = `module Test {
  struct Msg {
   0 optional long id = 9223372036854775807;
   1 optional bool enabled;
   2 optional bool explicit = true;
   3 optional unsigned int count;
  };
 };`
	doc, err := parser.NewParser(src, "probe.tars", nil).ParseString(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		options  map[string]string
		expected []string
	}{
		{"strict", map[string]string{"runtime": "tars", "long_type": "string", "ts": "true"}, []string{
			"id: string;", `type:()=>"9223372036854775807"`, "count: number;", `id:"bool",type:()=>false`,
		}},
		{"legacy", map[string]string{"compat": "tars2node", "ts": "true"}, []string{
			"id: number;", `id:"bool",writeAlways:true,type:()=>true`, `id:"bool",type:()=>true`,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := compiler.NewGeneratorContext(false)
			if err := classic(&compiler.GenerateRequest{Document: doc, BaseName: "probe", Options: tc.options}, ctx); err != nil {
				t.Fatal(err)
			}
			code := string(ctx.Files()["probeTars.ts"])
			for _, part := range tc.expected {
				if !strings.Contains(code, part) {
					t.Errorf("missing %q", part)
				}
			}
		})
	}
}

func TestNodeEscapesStringLiterals(t *testing.T) {
	idl := "module Quotes {\n" +
		"    const string TEXT = \"\\\"Tars\\\"\";\n" +
		"    const string CTRL = \"\x00\x07\x0b\x1b\u2028\U000e0001\";\n" +
		"    struct Message {\n" +
		"        0 require string name = TEXT;\n" +
		"        1 optional string breakout = \"\\\"; process.exit(1); //\";\n" +
		"        2 optional string slash = \"\\\\\\\"\";\n" +
		"        3 optional string ctrl = CTRL;\n" +
		"    };\n" +
		"};\n"

	tree := parser.NewMemorySourceTree(map[string]string{"quotes.tars": idl})
	pool, files, err := compiler.NewImporter(tree, nil).Import("quotes.tars")
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}

	// Default Node.js generator
	defaultCtx := compiler.NewGeneratorContext(false)
	defaultReq := &compiler.GenerateRequest{
		FileName: "quotes.tars",
		BaseName: "quotes",
		Document: files[0].Document,
		File:     files[0],
		Pool:     pool,
		Options:  map[string]string{},
	}
	if err := NewCodeGenerator().Generate(defaultReq, defaultCtx); err != nil {
		t.Fatalf("default node generate failed: %v", err)
	}
	defaultJS := string(defaultCtx.Files()["Quotes/quotes.js"])
	for _, want := range []string{
		`this.name = "\"Tars\"";`,
		`this.breakout = "\"; process.exit(1); //";`,
		`this.slash = "\\\"";`,
		`this.ctrl = "\u0000\u0007\u000b\u001b\u2028\udb40\udc01";`,
	} {
		if !strings.Contains(defaultJS, want) {
			t.Errorf("default quotes.js missing %q\n%s", want, defaultJS)
		}
	}

	// Classic runtime=tars Node.js generator
	classicCtx := compiler.NewGeneratorContext(false)
	classicReq := &compiler.GenerateRequest{
		FileName: "quotes.tars",
		BaseName: "quotes",
		Document: files[0].Document,
		File:     files[0],
		Pool:     pool,
		Options:  map[string]string{"runtime": "tars"},
	}
	if err := NewCodeGenerator().Generate(classicReq, classicCtx); err != nil {
		t.Fatalf("classic node generate failed: %v", err)
	}
	classicJS := string(classicCtx.Files()["quotesTars.js"])
	for _, want := range []string{
		`Quotes.TEXT = "\"Tars\"";`,
		`Quotes.CTRL = "\u0000\u0007\u000b\u001b\u2028\udb40\udc01";`,
		`type:()=>"\"; process.exit(1); //"`,
		`type:()=>"\\\""`,
	} {
		if !strings.Contains(classicJS, want) {
			t.Errorf("classic quotesTars.js missing %q\n%s", want, classicJS)
		}
	}
	for _, bad := range []string{`\a`, `\v`, `\U000e0001`} {
		if strings.Contains(defaultJS, bad) || strings.Contains(classicJS, bad) {
			t.Errorf("generated JS contains Go-only escape %q", bad)
		}
	}
}
