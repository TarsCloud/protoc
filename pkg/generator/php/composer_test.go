package php

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/parser"
)

func TestOptionalMetadata(t *testing.T) {
	const src = `module Probe {
        struct Defaults {
            0 require int marker;
            1 optional int priority = 5;
            2 optional int count;
            3 optional string label = "a";
            4 optional bool flag;
            5 optional float weight = 2;
            6 optional vector<byte> raw;
        };
    };`
	doc, err := parser.NewParser(src, "probe.tars", nil).ParseString(src)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := NewGenerator(dir).Generate(doc, "probe"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "Probe", "probe.php"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`'required'=>true,'type'=>\TARS::INT32)`,
		`'type'=>\TARS::INT32,'default'=>5`,
		`'type'=>\TARS::INT32,'default'=>0`,
		`'type'=>\TARS::STRING,'default'=>'a'`,
		`'type'=>\TARS::BOOL,'default'=>false`,
		`public $weight = (2 * 1.0);`,
		`'type'=>\TARS::VECTOR)`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %s in %s", want, data)
		}
	}
}
