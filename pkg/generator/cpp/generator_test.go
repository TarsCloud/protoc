package cpp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/parser"
)

func TestGenerateTarsCppProxyAndDispatch(t *testing.T) {
	idl := `
module DemoApp
{
	enum Status
	{
		STATUS_OK = 1,
		STATUS_ERR = 2
	};

	enum Offset
	{
		OFFSET_FIRST = 10,
		OFFSET_SECOND = 20
	};

	struct Item
	{
		0 require int id;
		1 optional string label = "def";
		2 optional vector<byte> raw;
		3 optional Status status = STATUS_OK;
		4 optional Offset offset;
	};

	key[Item, id];

	struct Payload
	{
		0 require bool ok;
		1 optional int count = 42;
		2 optional Item item;
		3 optional map<int, Item> items;
	};

	interface DemoService
	{
		int echo(Payload req, out Payload rsp);
		void notify(routekey int seq);
        void routed(routekey string keyValue);
	};
};
`
	p := parser.NewParser(idl, "demo.tars", nil)
	doc, err := p.ParseString(idl)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	tmpDir := t.TempDir()
	gen := NewGenerator(tmpDir)
	if err := gen.Generate(doc, "demo"); err != nil {
		t.Fatalf("generate failed: %v", err)
	}

	outPath := filepath.Join(tmpDir, "demo.h")
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read generated file: %v", err)
	}
	code := string(data)

	mustContain := []string{
		`#include "servant/ServantProxy.h"`,
		`#include "servant/Servant.h"`,
		`if (count != 42)`,
		`_os.write((tars::Int32)status, 3);`,
		`tars::Int32 eTemp3 = (tars::Int32)status;`,
		`offset = OFFSET_FIRST;`,
		`if (l.id != r.id) return l.id < r.id;`,
		`class DemoServicePrxCallback : public tars::ServantProxyCallback`,
		`class DemoServiceCoroPrxCallback : public DemoServicePrxCallback`,
		`struct Promiseecho : virtual public tars::TC_HandleBase`,
		`_is.read(_result->rsp, 2, true);`,
		`callback_echo(_ret, std::move(rsp));`,
		`void coro_echo(DemoServiceCoroPrxCallbackPtr callback`,
		`tars::Future<DemoServicePrxCallbackPromise::PromiseechoPtr> promise_async_echo(`,
		`class DemoServiceProxy : public tars::ServantProxy`,
		`typedef tars::TC_AutoPtr<DemoServiceProxy> DemoServicePrx;`,
		`DemoServiceProxy* tars_open_trace(bool traceParams = false)`,
		`return (DemoServiceProxy*)ServantProxy::tars_open_trace(traceParams);`,
		`tars_invoke(tars::TARSNORMAL, "echo"`,
		`tars_invoke_async(callback ? tars::TARSNORMAL : tars::TARSONEWAY, "notify"`,
		`class DemoService : public tars::Servant`,
		`int onDispatch(tars::TarsCurrentPtr _current, vector<char> &_sResponseBuffer)`,
		`UniAttribute<tars::BufferWriterVector, tars::BufferReader> _tarsAttr_;`,
	}
	for _, value := range []string{"keyValue", "tars::TC_Common::tostr(seq)"} {
		stmt := "_mStatus[tars::ServantProxy::STATUS_GRID_KEY] = " + value + ";"
		if n := strings.Count(code, stmt); n != 4 {
			t.Errorf("expected route key on synchronous, async, promise and coroutine paths, got %d copies of %s", n, stmt)
		}
	}
	for _, want := range mustContain {
		if !strings.Contains(code, want) {
			t.Errorf("generated C++ header missing expected snippet %q", want)
		}
	}
}

func TestGenerateCppEnumFieldDefaults(t *testing.T) {
	idl := `
module EnumDefaults
{
	enum ImplicitZero
	{
		IMPLICIT_ZERO,
		IMPLICIT_ONE
	};

	enum ExplicitNonZero
	{
		EXPLICIT_FIRST = 10,
		EXPLICIT_SECOND = 20
	};

	struct Values
	{
		0 optional ImplicitZero implicitZero;
		1 optional ExplicitNonZero explicitNonZero;
		2 optional ExplicitNonZero explicitDefault = EXPLICIT_SECOND;
	};
};
`

	p := parser.NewParser(idl, "enum_defaults.tars", nil)
	doc, err := p.ParseString(idl)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	code := NewGenerator("").GenerateCode(doc, "enum_defaults")
	for _, want := range []string{
		"implicitZero = IMPLICIT_ZERO;",
		"explicitNonZero = EXPLICIT_FIRST;",
		"explicitDefault = EXPLICIT_SECOND;",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("generated C++ missing enum default %q", want)
		}
	}
	if strings.Contains(code, "explicitNonZero = (EnumDefaults::ExplicitNonZero)0;") {
		t.Error("non-zero enum field must not be initialized with numeric zero")
	}
}

func TestGenerateCppMultiNamespaceAndIncludedEnums(t *testing.T) {
	tmpDir := t.TempDir()
	commonTars := `module InteropCommon {
    enum CommonStatus {
        COMMON_OK = 0,
        COMMON_WARN = 1
    };
    struct CommonMeta {
        0 require string traceId;
    };
};`
	complexTars := `#include "common.tars"
module FirstNs {
    struct FirstItem {
        0 require int id;
        1 optional InteropCommon::CommonStatus status = COMMON_OK;
        2 optional InteropCommon::CommonMeta meta;
    };
};
module SecondNs {
    struct SecondItem {
        0 require string label;
    };
};`

	if err := os.WriteFile(filepath.Join(tmpDir, "common.tars"), []byte(commonTars), 0644); err != nil {
		t.Fatal(err)
	}
	complexPath := filepath.Join(tmpDir, "complex.tars")
	if err := os.WriteFile(complexPath, []byte(complexTars), 0644); err != nil {
		t.Fatal(err)
	}

	p := parser.NewParser(complexTars, complexPath, []string{tmpDir})
	doc, err := p.Parse()
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	outDir := t.TempDir()
	if err := NewGenerator(outDir).Generate(doc, "complex"); err != nil {
		t.Fatalf("generate failed: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(outDir, "complex.h"))
	if err != nil {
		t.Fatalf("read complex.h: %v", err)
	}
	code := string(raw)

	mustContain := []string{
		`#include "common.h"`,
		`namespace FirstNs`,
		`namespace SecondNs`,
		`struct FirstItem : public tars::TarsStructBase`,
		`struct SecondItem : public tars::TarsStructBase`,
		`status = InteropCommon::COMMON_OK;`,
		`_os.write((tars::Int32)status, 1);`,
		`tars::Int32 eTemp1 = (tars::Int32)status;`,
		`meta.resetDefautlt();`,
	}
	for _, want := range mustContain {
		if !strings.Contains(code, want) {
			t.Errorf("complex.h missing %q\n--- generated ---\n%s", want, code)
		}
	}
	if strings.Contains(code, "status.resetDefautlt()") {
		t.Errorf("included enum status must not call .resetDefautlt()")
	}
}

func TestLegacyProtocolHeaderGuard(t *testing.T) {
	for _, tc := range []struct{ module, base, guard string }{
		{"tars", "BaseF", "__BASEF_H_"},
		{"tars", "EndpointF", "__ENDPOINTF_H_"},
		{"App", "BaseF", "TARSC_CPP_"},
		{"tars", "User", "TARSC_CPP_"},
	} {
		doc := &ast.Document{Namespaces: []*ast.Namespace{{Name: tc.module}}}
		header := NewGenerator("").GenerateCode(doc, tc.base)
		if !strings.Contains(header, "#ifndef "+tc.guard) || !strings.Contains(header, "#define "+tc.guard) {
			t.Errorf("wrong guard for %s/%s: expected %s", tc.module, tc.base, tc.guard)
		}
	}
}
