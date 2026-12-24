package typescript

import (
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/compiler"
	"github.com/TarsCloud/protoc/pkg/parser"
)

func TestDefaultTypeScriptEscapesStringLiterals(t *testing.T) {
	idl := "module Quotes {\n" +
		"    enum State { OPEN = 1, CLOSED = 2 };\n" +
		"    const string TEXT = \"\\\"Tars\\\"\";\n" +
		"    const string INJECT = \"\\\"; process.exit(1); //\";\n" +
		"    const string CTRL = \"\x00\x07\x0b\x1b\u2028\U000e0001\";\n" +
		"    const string UNICODE = \"\\\\u0022; process.exit(2); //\";\n" +
		"    struct Message {\n" +
		"        0 require string name = TEXT;\n" +
		"        1 optional string title = \"\\\"hello\\\"\";\n" +
		"        2 optional string single = \"\\\"\";\n" +
		"        3 optional string slash = \"\\\\\\\"\";\n" +
		"        4 optional string breakout = \"\\\"; process.exit(3); //\";\n" +
		"        5 optional State state = CLOSED;\n" +
		"    };\n" +
		"};\n"

	tree := parser.NewMemorySourceTree(map[string]string{"quotes.tars": idl})
	pool, files, err := compiler.NewImporter(tree, nil).Import("quotes.tars")
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}

	ctx := compiler.NewGeneratorContext(false)
	req := &compiler.GenerateRequest{
		FileName: "quotes.tars",
		BaseName: "quotes",
		Document: files[0].Document,
		File:     files[0],
		Pool:     pool,
		Options:  map[string]string{},
	}
	if err := NewCodeGenerator().Generate(req, ctx); err != nil {
		t.Fatalf("generate failed: %v", err)
	}

	raw, ok := ctx.Files()["quotes/types.ts"]
	if !ok {
		t.Fatalf("missing quotes/types.ts, got: %v", ctx.FileList())
	}
	code := string(raw)

	for _, want := range []string{
		`export const TEXT: string = "\"Tars\"";`,
		`export const INJECT: string = "\"; process.exit(1); //";`,
		`export const CTRL: string = "\u0000\u0007\u000b\u001b\u2028\udb40\udc01";`,
		`export const UNICODE: string = "\\u0022; process.exit(2); //";`,
		`public name: string = "\"Tars\"";`,
		`public title: string = "\"hello\"";`,
		`public single: string = "\"";`,
		`public slash: string = "\\\"";`,
		`public breakout: string = "\"; process.exit(3); //";`,
		`public state: State = State.CLOSED;`,
	} {
		if !strings.Contains(code, want) {
			t.Errorf("types.ts missing %q\n%s", want, code)
		}
	}

	for _, bad := range []string{`= "";`, `\a`, `\v`, `\U000e0001`} {
		if strings.Contains(code, bad) {
			t.Errorf("types.ts contains unexpected sequence %q\n%s", bad, code)
		}
	}
}
