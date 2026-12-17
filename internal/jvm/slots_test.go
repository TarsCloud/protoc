package jvm

import (
	"testing"

	"github.com/TarsCloud/protoc/pkg/ast"
)

func TestFullConstructorLimit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		kotlin bool
		kind   ast.BuiltinKind
		limit  int
	}{
		{"Java long", false, ast.KindLong, 127},
		{"Java int", false, ast.KindInt, 254},
		{"Kotlin double", true, ast.KindDouble, 124},
		{"Kotlin int", true, ast.KindInt, 245},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &ast.Struct{}
			for i := 0; i <= tc.limit; i++ {
				s.Fields = append(s.Fields, &ast.Field{Tag: i, Type: &ast.BuiltinType{Kind: tc.kind}})
				if FitsConstructor(s, tc.kotlin) != (i < tc.limit) {
					t.Fatalf("unexpected decision for %d fields", i+1)
				}
			}
		})
	}
}
