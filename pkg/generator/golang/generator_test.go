package golang

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/parser"
)

func TestGenerateTarsGoProxyAndDispatch(t *testing.T) {
	idl := `
module DemoApp
{
	enum Status
	{
		STATUS_OK = 1,
		STATUS_ERR = 2
	};

	struct Item
	{
		0 require int id;
		1 optional string label = "def";
		2 optional vector<byte> raw;
		3 optional Status status = STATUS_OK;
	};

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
		void notify(int seq);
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

	outPath := filepath.Join(tmpDir, "demoapp", "demo.go")
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read generated file: %v", err)
	}
	code := string(data)

	mustContain := []string{
		"package demoapp",
		"Status_STATUS_OK",
		"Status_STATUS_ERR Status = 2",
		"st.Status = Status_STATUS_OK",
		"st.Count = 42",
		"*st = Payload{}\n\tst.ResetDefault()",
		"*st = Item{}\n\t\tst.ResetDefault()",
		"WriteBlock(buf *codec.Buffer, tag byte) error",
		"ReadBlock(readBuf *codec.Reader, tag byte, require bool) error",
		"buf.WriteHead(codec.SimpleList, 2)",
		"buf.WriteSliceInt8(",
		"readBuf.ReadSliceInt8(",
		"type DemoServiceServant interface",
		"type DemoServiceServantWithContext interface",
		"func NewDemoServiceClient(",
		"func (obj *DemoService) EchoWithContext(",
		"func (obj *DemoService) NotifyOneWayWithContext(",
		"func (obj *DemoService) Dispatch(",
		"obj.servant.TarsInvoke(tarsCtx, 0, \"echo\"",
		"obj.servant.TarsInvoke(tarsCtx, 1, \"notify\"",
	}
	for _, want := range mustContain {
		if !strings.Contains(code, want) {
			t.Errorf("generated Go code missing expected snippet %q", want)
		}
	}
}

func TestGenerateGoCrossNamespaceIncludeAndModulePrefix(t *testing.T) {
	tmpDir := t.TempDir()
	commonTars := `module InteropCommon {
    enum CommonStatus {
        COMMON_OK = 0,
        COMMON_ERR = 2
    };
    struct CommonMeta {
        0 require string traceId;
    };
};`
	complexTars := `#include "common.tars"
module InteropTest {
    struct Envelope {
        0 require InteropCommon::CommonMeta meta;
        1 optional InteropCommon::CommonStatus status = COMMON_OK;
        2 optional vector<InteropCommon::CommonMeta> history;
    };
    interface ComplexSvc {
        InteropCommon::CommonStatus check(InteropCommon::CommonMeta meta, out InteropCommon::CommonMeta echoed);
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
	gen := NewGenerator(outDir)
	gen.SetModulePrefix("tars-interop-go/gen")
	if err := gen.Generate(doc, "complex"); err != nil {
		t.Fatalf("generate failed: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(outDir, "interoptest", "complex.go"))
	if err != nil {
		t.Fatalf("read complex.go: %v", err)
	}
	code := string(raw)

	mustContain := []string{
		`package interoptest`,
		`"tars-interop-go/gen/interopcommon"`,
		`Meta`,
		`interopcommon.CommonMeta`,
		`interopcommon.CommonStatus`,
		`st.Status = interopcommon.CommonStatus_COMMON_OK`,
		`buf.WriteInt32(int32(st.Status), 1)`,
		`readBuf.ReadInt32((*int32)(&st.Status), 1, false)`,
		`Check(meta *interopcommon.CommonMeta, echoed *interopcommon.CommonMeta) (ret interopcommon.CommonStatus, err error)`,
	}
	for _, want := range mustContain {
		if !strings.Contains(code, want) {
			t.Errorf("complex.go missing %q\n--- generated ---\n%s", want, code)
		}
	}
	if strings.Contains(code, "st.Status.ResetDefault()") {
		t.Errorf("included enum Status must not call .ResetDefault()")
	}
}
