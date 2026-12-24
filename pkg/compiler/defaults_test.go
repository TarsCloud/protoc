package compiler

import (
	"fmt"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/parser"
)

func TestDefaultIntegerLimits(t *testing.T) {
	for _, tc := range []struct{ typ, min, max, below, above string }{
		{"byte", "-128", "127", "-129", "128"},
		{"short", "-32768", "32767", "-32769", "32768"},
		{"int", "-2147483648", "2147483647", "-2147483649", "2147483648"},
		{"long", "-9223372036854775808", "9223372036854775807", "-9223372036854775809", "9223372036854775808"},
		{"unsigned byte", "0", "255", "-1", "256"},
		{"unsigned short", "0", "65535", "-1", "65536"},
		{"unsigned int", "0", "4294967295", "-1", "4294967296"},
	} {
		for _, n := range []string{tc.min, tc.max, tc.below, tc.above} {
			t.Run(tc.typ+"/"+n, func(t *testing.T) {
				src := fmt.Sprintf("module Demo { struct Data { 0 optional %s level = %s; }; };", tc.typ, n)
				_, _, err := NewImporter(parser.NewMemorySourceTree(map[string]string{"limit.tars": src}), nil).Import("limit.tars")
				if n == tc.min || n == tc.max {
					if err != nil {
						t.Fatal(err)
					}
				} else if err == nil || !strings.Contains(err.Error(), tc.typ+" (field Data.level)") {
					t.Fatalf("wrong diagnostic: %v", err)
				}
			})
		}
	}
}

func TestDefaultExpressions(t *testing.T) {
	for _, tc := range []struct{ decl, typ, value, want, fail string }{
		{"const int A=128; const int B=A;", "byte", "B", "", "out of range"},
		{"const int A=-1;", "unsigned int", "A", "", "negative default"},
		{"const byte A=128;", "int", "A", "", "out of range"},
		{"const int A=B; const int B=A;", "int", "B", "", "cyclic constant"},
		{"const int A=010; const int B=A;", "byte", "B", "8", ""},
		{"const int MASK=0x2A;", "float", "MASK", "42", ""},
		{"", "int", "-010", "-8", ""},
		{"", "int", "00", "0", ""},
		{"", "int", "08", "", "invalid octal"},
		{"", "State", "20", "CLOSED", ""},
		{"const int N=20;", "State", "N", "CLOSED", ""},
		{"", "State", "0x14", "CLOSED", ""},
		{"", "State", "OPEN", "OPEN", ""},
		{"", "State", "State::OPEN", "OPEN", ""},
		{"", "State", "Demo::State::OPEN", "OPEN", ""},
		{"", "int", "OPEN", "10", ""},
		{"", "int", "State::OPEN", "10", ""},
		{"", "int", "Demo::State::OPEN", "10", ""},
		{"", "State", "Other::OPEN", "", "incompatible default"},
		{"", "State", "999", "", "incompatible default"},
		{"", "State", "UNKNOWN", "", "incompatible default"},
	} {
		t.Run(tc.typ+"/"+tc.value, func(t *testing.T) {
			src := fmt.Sprintf("module Demo { enum State { OPEN=10,CLOSED=20 }; %s struct Data {0 optional %s x=%s;};};", tc.decl, tc.typ, tc.value)
			pool, files, err := NewImporter(parser.NewMemorySourceTree(map[string]string{"expr.tars": src}), nil).Import("expr.tars")
			if tc.fail != "" {
				if err == nil || !strings.Contains(err.Error(), tc.fail) {
					t.Fatalf("expected %q, got %v", tc.fail, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			req := GenerateRequest{Pool: pool, File: files[0]}
			ns, err := req.ResolvedNamespace(files[0].Document.Namespaces[0])
			if err != nil {
				t.Fatal(err)
			}
			if got := ns.Structs[0].Fields[0].DefaultValue; got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestNumericDefaultBoundaries(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"enum E { LOW = -2147483648, HIGH = 2147483647 };", ""},
		{"enum E { ALIAS = 1, ALSO = ALIAS, AGAIN = 1 };", ""},
		{"enum E { N = -2147483649 };", "out of range for int32"},
		{"enum E { N = 2147483648 };", "out of range for int32"},
		{"enum E { N = 0x80000000 };", "out of range for int32"},
		{"enum E { N = 2147483647, NEXT };", "out of range for int32"},
		{"const float MAX = 3.4028235e38; const float MIN = 1.40129846e-45;", ""},
		{"const double MAX = 1.7976931348623157e308; const double MIN = 5e-324;", ""},
		{"const float ZERO = -0.0e-50; const double D = 0e200;", ""},
		{"const float F = 3.5e38;", "floating-point float"},
		{"const float F = -3.5e38;", "floating-point float"},
		{"const double D = 1e309;", "floating-point double"},
		{"const double D = -1e-400;", "underflows to zero"},
		{"const float F = -1e-50;", "underflows to zero"},
		{"const double D = 3.5e38; const double COPY = D; struct T {0 optional float f = COPY;};", "floating-point float"},
		{"const double D = 1e-50; struct T {0 require float f = D;};", "underflows to zero"},
	} {
		t.Run(tc.body, func(t *testing.T) {
			src := "module Demo { " + tc.body + " };"
			_, _, err := NewImporter(parser.NewMemorySourceTree(map[string]string{"numeric.tars": src}), nil).Import("numeric.tars")
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
