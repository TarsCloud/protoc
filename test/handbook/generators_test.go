package handbook_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/compiler"
	"github.com/TarsCloud/protoc/pkg/generator/cpp"
	"github.com/TarsCloud/protoc/pkg/generator/csharp"
	"github.com/TarsCloud/protoc/pkg/generator/rust"
	"github.com/TarsCloud/protoc/pkg/generator/swift"
)

// Run on Go-only PR workers. The matching SDK tests compile these same
// fixtures and exercise dispatch, decoding and enum aliases at runtime.
func generate(t *testing.T, backend compiler.CodeGenerator, fixture string, deps ...string) map[string][]byte {
	t.Helper()
	sources := map[string]string{}
	for _, name := range append(deps, fixture) {
		b, err := os.ReadFile(filepath.Join("fixtures", name))
		if err != nil {
			t.Fatal(err)
		}
		sources[filepath.Base(name)] = string(b)
	}
	req := linked(t, filepath.Base(fixture), sources)
	if backend.Name() == "swift" {
		req.Options = map[string]string{"models_only": "true"}
	}
	return render(t, backend, req)
}

func TestImplicitEnumZero(t *testing.T) {
	code := string(generate(t, rust.NewCodeGenerator(), "Boundaries.tars")["Boundaries.rs"])
	for _, fragment := range []string{"Self(0)", "implicit_state: Default::default()", "status: State::CLOSED"} {
		if !strings.Contains(code, fragment) {
			t.Errorf("missing Rust initialization %q", fragment)
		}
	}
}

func TestEnumAliases(t *testing.T) {
	header := string(generate(t, cpp.NewCodeGenerator(), "Aliases.tars")["Aliases.h"])
	if !strings.Contains(header, "case OLD:") || strings.Contains(header, "case NEW:") ||
		strings.Contains(header, "case ALSO:") || !strings.Contains(header, `s == "NEW"`) {
		t.Error("C++ must accept both spellings and print the first one")
	}
	model := string(generate(t, swift.NewCodeGenerator(), "Aliases.tars")["Aliases/AliasesTypes.swift"])
	if strings.Count(model, "case oLD = 1") != 1 || !strings.Contains(model, "static let nEW: Self = .oLD") ||
		!strings.Contains(model, "static let aLSO: Self = .oLD") {
		t.Error("Swift must emit aliases as references to the canonical case")
	}
}

func TestCSharpEnumRPC(t *testing.T) {
	files := generate(t, csharp.NewCodeGenerator(), "shared/Job.tars", "shared/State.tars")
	for name, fragments := range map[string][]string{
		"Job.cs":          {"global::Common.State.CLOSED", "List<global::Common.Info>", "Dictionary<string, global::Common.State>"},
		"OrderPrx.cs":     {"os.Write((int)next, 1)", "(State)ist.Read(", "previous = (global::Common.State)ist.Read(", "Task<global::Common.State>"},
		"OrderServant.cs": {"var next = (global::Common.State)ist.Read(", "os.Write((int)result, 0)", "os.Write((int)previous, 2)"},
	} {
		for _, f := range fragments {
			if !strings.Contains(string(files["Business/"+name]), f) {
				t.Errorf("%s missing %q", name, f)
			}
		}
	}
}
