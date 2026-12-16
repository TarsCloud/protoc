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
