package classic

import (
	"go/ast"
	goparser "go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/compiler"
	"github.com/TarsCloud/protoc/pkg/parser"
)

func TestClassicEscapesStringLiteralsAndHeader(t *testing.T) {
	idl := `module Quotes {
    enum State {
        OPEN = 1,
        CLOSED = 2
    };
    const State DEFAULT_STATE = 2;
    const string TEXT = "\"Tars\"";
    const string INJECT = "\"); func init() { println(\"PWNED\") }; const ( _ = \"";
    struct Message {
        0 require string name = TEXT;
        1 optional string title = "\"hello\"";
        2 optional string single = "\"";
        3 optional string slash = "\\\"";
        4 optional string breakout = "\"; println(\"PWNED_FIELD\"); _ = \"";
        5 optional State state = DEFAULT_STATE;
    };
};`

	tree := parser.NewMemorySourceTree(map[string]string{
		"quotes.tars": idl,
	})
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
		Options:  map[string]string{"compat": "tars2go"},
	}
	if err := Generate(req, ctx); err != nil {
		t.Fatalf("classic Generate failed: %v", err)
	}

	raw, ok := ctx.Files()["Quotes/quotes.go"]
	if !ok {
		t.Fatalf("missing Quotes/quotes.go, got files: %v", ctx.FileList())
	}
	code := string(raw)

	fset := token.NewFileSet()
	parsed, err := goparser.ParseFile(fset, "quotes.go", code, 0)
	if err != nil {
		t.Fatalf("generated Go failed to parse: %v\n%s", err, code)
	}

	for _, decl := range parsed.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "init" {
			t.Fatalf("unexpected injected init() function in generated Go:\n%s", code)
		}
	}

	for _, want := range []string{
		`DEFAULT_STATE State  = State_CLOSED`,
		`TEXT          string = "\"Tars\""`,
		`INJECT        string = "\"); func init() { println(\"PWNED\") }; const ( _ = \""`,
		`st.Name = "\"Tars\""`,
		`st.Title = "\"hello\""`,
		`st.Single = "\""`,
		`st.Slash = "\\\""`,
		`st.Breakout = "\"; println(\"PWNED_FIELD\"); _ = \""`,
		`st.State = State_CLOSED`,
	} {
		if !strings.Contains(code, want) {
			t.Errorf("generated Go missing %q\n%s", want, code)
		}
	}
}

func TestClassicSanitizesSourceHeaderNewline(t *testing.T) {
	idl := `module HeaderTest { struct S { 0 require int id; }; };`
	tree := parser.NewMemorySourceTree(map[string]string{
		"bad\nname.tars": idl,
	})
	pool, files, err := compiler.NewImporter(tree, nil).Import("bad\nname.tars")
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}
	files[0].Name = "bad\nfunc init(){}.tars"

	ctx := compiler.NewGeneratorContext(false)
	req := &compiler.GenerateRequest{
		FileName: files[0].Name,
		BaseName: "safe",
		Document: files[0].Document,
		File:     files[0],
		Pool:     pool,
		Options:  map[string]string{"compat": "tars2go"},
	}
	if err := Generate(req, ctx); err != nil {
		t.Fatalf("classic Generate failed: %v", err)
	}
	for name, data := range ctx.Files() {
		code := string(data)
		if !strings.Contains(code, "// This file was generated from bad func init(){}.tars\n") {
			t.Errorf("%s did not sanitize header comment:\n%s", name, code)
		}
	}
}
