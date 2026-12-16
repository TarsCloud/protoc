package main

import (
	"os"
	"testing"
)

func TestVectorSelection(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir("../../.."); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(cwd); err != nil {
			t.Error(err)
		}
	})
	for _, group := range []string{"BIN-01", "BIN-02", "BIN-03", "BIN-04", "BIN-05", "BIN-06", "BIN-08", "BIN-09", "BIN-10", "BIN-15", "BIN-18"} {
		cases, err := selectSamples(group, "P0")
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range cases {
			if s.group != group {
				t.Fatalf("unexpected %s for %s", s.group, group)
			}
			switch s.id {
			case "legacy":
				if len(s.inputs) != 0 || s.canonical == s.wires[0] {
					t.Fatal("legacy must decode and normalize only")
				}
			case "reuse":
				if len(s.wires) < 2 || len(s.wires) != len(s.inputs) || s.wires[0] == s.canonical {
					t.Fatal("reuse must decode distinct messages")
				}
			default:
				if len(s.inputs) != 1 || len(s.wires) != 1 {
					t.Fatalf("bad input count %s", s.id)
				}
			}
		}
	}
	if _, err := selectSamples("BIN-999", ""); err == nil {
		t.Fatal("empty selection must fail")
	}
}
