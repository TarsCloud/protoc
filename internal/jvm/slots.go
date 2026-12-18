// Package jvm checks method descriptors shared by the JVM backends.
package jvm

import (
	"fmt"

	"github.com/TarsCloud/protoc/pkg/ast"
)

func width(t ast.Type) int {
	if b, ok := t.(*ast.BuiltinType); ok {
		switch b.Kind {
		case ast.KindLong, ast.KindDouble:
			return 2
		case ast.KindVoid:
			return 0
		}
	}
	return 1
}

// Validate checks the largest generated signature, including synthetic parameters.
// JVMS 4.3.3 includes the receiver of an instance method in the 255 unit limit.
func Validate(doc *ast.Document, lang string, client, coroutines bool) error {
	for _, ns := range doc.Namespaces {
		for _, iface := range ns.Interfaces {
			for _, op := range iface.Operations {
				in, out, holders := 0, 0, 0
				for _, p := range op.Params {
					if p.IsOut {
						out += width(p.Type)
						holders++
					} else {
						in += width(p.Type)
					}
				}
				slots := 1 + in + holders
				if client {
					slots++ // context
					if lang != "android" {
						slots = max(slots, 1+in+2, 1+out+width(op.ReturnType)) // async callback + context, response callback
					}
					if coroutines {
						// Static suspend extension: receiver, context, continuation, default masks and marker.
						masks := (len(op.Params) + 1 + 31) / 32
						slots = max(slots, in+holders+4+masks)
					}
				}
				if slots > 255 {
					return fmt.Errorf("%s: %s.%s requires %d JVM parameter slots (maximum 255 including generated arguments); group parameters in a struct", lang, iface.Name, op.Name, slots)
				}
			}
		}
	}
	return nil
}

// FitsConstructor checks the full-field constructor. Primitive fields remain
// unboxed in both backends. Kotlin also emits a default mask and marker.
func FitsConstructor(s *ast.Struct, kotlin bool) bool {
	slots := 1 // this
	for _, f := range s.Fields {
		slots += width(f.Type)
	}
	if kotlin {
		slots += (len(s.Fields)+31)/32 + 1
	}
	return slots <= 255
}
