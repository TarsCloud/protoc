package handbook_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/compiler"
	"github.com/TarsCloud/protoc/pkg/generator/csharp"
	"github.com/TarsCloud/protoc/pkg/generator/golang"
	"github.com/TarsCloud/protoc/pkg/generator/objc"
	"github.com/TarsCloud/protoc/pkg/generator/php"
	"github.com/TarsCloud/protoc/pkg/generator/python"
	"github.com/TarsCloud/protoc/pkg/generator/rust"
	"github.com/TarsCloud/protoc/pkg/generator/swift"
	"github.com/TarsCloud/protoc/pkg/parser"
)

func linked(t *testing.T, file string, sources map[string]string) *compiler.GenerateRequest {
	t.Helper()
	pool, targets, err := compiler.NewImporter(parser.NewMemorySourceTree(sources), nil).Import(file)
	if err != nil {
		t.Fatal(err)
	}
	return &compiler.GenerateRequest{Pool: pool, File: targets[0], Document: targets[0].Document,
		FileName: file, BaseName: strings.TrimSuffix(file, ".tars")}
}

func render(t *testing.T, backend compiler.CodeGenerator, req *compiler.GenerateRequest) map[string][]byte {
	t.Helper()
	ctx := compiler.NewGeneratorContext(false)
	if err := backend.Generate(req, ctx); err != nil {
		t.Fatal(err)
	}
	return ctx.Files()
}

func TestRepeatedModules(t *testing.T) {
	req := linked(t, "Split.tars", map[string]string{"Split.tars": `
module Trade { struct Buyer { 0 require string name; }; };
module Shop { struct Store { 0 require string title; }; };
module Trade { struct Sale { 0 require Buyer owner; }; };`})

	for _, tc := range []struct {
		backend           compiler.CodeGenerator
		path, first, last string
	}{
		{golang.NewCodeGenerator(), "trade/Split.go", "type Buyer struct", "type Sale struct"},
		{csharp.NewCodeGenerator(), "Trade/Split.cs", "class Buyer", "class Sale"},
		{php.NewCodeGenerator(), "Trade/Split.php", "class Buyer", "class Sale"},
		{swift.NewCodeGenerator(), "Trade/TradeTypes.swift", "struct Buyer", "struct Sale"},
		{objc.NewCodeGenerator(), "TradeSplit.h", "@interface TradeBuyer", "@interface TradeSale"},
		{rust.NewCodeGenerator(), "Split.rs", "struct Buyer", "struct Sale"},
	} {
		req.Options = nil
		if tc.backend.Name() == "swift" || tc.backend.Name() == "objc" {
			req.Options = map[string]string{"models_only": "true"}
		}
		code := string(render(t, tc.backend, req)[tc.path])
		for _, want := range []string{tc.first, tc.last} {
			if strings.Count(code, want) != 1 {
				t.Errorf("%s: expected exactly one %q", tc.path, want)
			}
		}
	}
	if len(req.Document.Namespaces) != 3 || len(req.Document.Namespaces[0].Structs) != 1 {
		t.Fatal("generation modified original module blocks")
	}
}

func TestPythonSameFileAndTransitiveTypes(t *testing.T) {
	req := linked(t, "Use.tars", map[string]string{
		"Base.tars":   `module Base {struct User {0 require int id;};};`,
		"Middle.tars": "#include \"Base.tars\"\nmodule Middle {struct Record {0 require Base::User user;};};",
		"Use.tars": "#include \"Middle.tars\"\n" + `
module A {struct User {0 require string name;};};
module B {struct User {0 require map<string,vector<Base::User>> users;1 require A::User owner;};};`,
	})
	gen := python.NewCodeGenerator()
	code := string(render(t, gen, req)["B/Use.py"])
	for _, want := range []string{"import Base.Base as _tars_dep0", "tarscore.vctclass(_tars_dep0.User)", "import A.Use as _tars_dep2", "lambda: _tars_dep2.User()"} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %s", want)
		}
	}
	req.Options = map[string]string{"layout": "flat"}
	if err := gen.Generate(req, compiler.NewGeneratorContext(false)); err == nil || !strings.Contains(err.Error(), "both export User") {
		t.Fatalf("flat collision: %v", err)
	}
}

func TestSwiftIncrementalOutput(t *testing.T) {
	out := t.TempDir()
	gen := swift.NewCodeGenerator()
	generate := func(file, source string) error {
		req := linked(t, file, map[string]string{file: source})
		req.OutputTarget = out
		req.Options = map[string]string{"models_only": "true"}
		ctx := compiler.NewGeneratorContext(false)
		if err := gen.Generate(req, ctx); err != nil {
			return err
		}
		return ctx.FlushToDir(out)
	}
	for _, file := range []string{"App.tars", "App.tars", "Service.tars"} {
		src := `module App {struct Job {0 require int id;};};`
		if file == "Service.tars" {
			src = `module App {interface Service {void run();};};`
		}
		if err := generate(file, src); err != nil {
			t.Fatal(err)
		}
	}
	if err := generate("Other.tars", `module App {struct Other {0 require int id;};};`); err == nil || !strings.Contains(err.Error(), "namespaced") {
		t.Fatalf("expected source conflict, got %v", err)
	}
	data, err := os.ReadFile(filepath.Join(out, "App", "AppTypes.swift"))
	if err != nil || !strings.Contains(string(data), "struct Job") {
		t.Fatalf("lost existing models: %v", err)
	}
}

func TestSameModuleRustAndSwift(t *testing.T) {
	req := linked(t, "Query.tars", map[string]string{
		"Models.tars": `module App {enum State { OPEN = 10, CLOSED = 20 }; struct Job {0 require int id;};};`,
		"Query.tars": "#include \"Models.tars\"\n" + `
module App {struct ResultSet {0 require vector<Job> jobs;}; interface Lookup {State next(out Job job);};};`,
	})
	code := string(render(t, rust.NewCodeGenerator(), req)["Query.rs"])
	if !strings.Contains(code, "use super::super::models::app::*;") {
		t.Fatal("Rust import must follow the filename and the IDL module")
	}
	req.Options = map[string]string{"models_only": "true", "namespaced": "true"}
	sw := swift.NewCodeGenerator()
	model := string(render(t, sw, req)["App/App_QueryTypes.swift"])
	if !strings.Contains(model, "struct App_ResultSet") || !strings.Contains(model, "jobs: [App_Job]") {
		t.Fatal("Swift did not preserve the module prefix in nested types")
	}
	req.Options = map[string]string{"namespaced": "true"}
	if err := sw.Generate(req, compiler.NewGeneratorContext(false)); err == nil {
		t.Fatal("accepted namespaced without models_only")
	}
}

func TestPythonQualifiedEnumDefault(t *testing.T) {
	req := linked(t, "Orders.tars", map[string]string{
		"Common.tars": `module Common {enum State {READY = 21};};`,
		"Orders.tars": "#include \"Common.tars\"\n" + `
module Orders {enum State {CLOSED = 20}; struct Pair {
  0 optional State current = CLOSED;
  1 optional Common::State other = Common::State::READY;
};};`,
	})
	code := string(render(t, python.NewCodeGenerator(), req)["Orders/Orders.py"])
	if !strings.Contains(code, "lambda: State.CLOSED") || !strings.Contains(code, "lambda: _tars_dep0.State.READY") {
		t.Fatal("qualified enum member incorrectly bound to local State")
	}
}

func TestRustThirdModuleOwners(t *testing.T) {
	for _, direct := range []string{"", "#include \"Types.tars\"\n"} {
		req := linked(t, "Gateway.tars", map[string]string{
			"Types.tars":   `module App { enum State { OPEN = 10 }; struct Job { 0 require int id; }; };`,
			"Service.tars": "#include \"Types.tars\"\n" + `module App { struct Batch { 0 require vector<Job> jobs; }; };`,
			"Gateway.tars": direct + "#include \"Service.tars\"\n" + `module Gateway {
				struct View { 0 require App::Job job; 1 optional map<string, App::Batch> groups; };
				interface Lookup { App::State next(out App::Job job); };
			};`,
		})
		code := string(render(t, rust.NewCodeGenerator(), req)["Gateway.rs"])
		for _, path := range []string{"types::app::Job", "types::app::State", "service::app::Batch"} {
			if !strings.Contains(code, "super::super::"+path) {
				t.Errorf("missing defining file in %s (extra include %q)", path, direct)
			}
		}
	}
}

func TestObjectiveCDependencyHeaders(t *testing.T) {
	const shared = "module Base { enum Status {OK}; struct Item {0 require int id;}; };"
	const use = "module Consumer { struct Entry {0 require Base::Item item; 1 require Base::Status status;}; };"
	for _, test := range []struct{ source, header string }{
		{"#include \"Public.tars\"\n" + use, "BasePublic.h"},
		{shared + "\n" + use, "BaseUse.h"},
	} {
		req := linked(t, "Use.tars", map[string]string{"Public.tars": shared, "Use.tars": test.source})
		req.Options = map[string]string{"models_only": "true"}
		header := string(render(t, objc.NewCodeGenerator(), req)["ConsumerUse.h"])
		if strings.Count(header, `#import "`+test.header+`"`) != 1 {
			t.Fatalf("missing or duplicate import %s", test.header)
		}
	}
}
