package node

import (
	"fmt"
	"strings"

	"github.com/TarsCloud/protoc/pkg/ast"
)

// Web models use native containers even for byte vectors and nested values.
// Return the field type and a fresh initializer for each instance.
func webValue(t ast.Type, ns, longType, def string) (string, string) {
	switch v := t.(type) {
	case *ast.VectorType:
		elem, _ := webValue(v.ElementType, ns, longType, "")
		return elem + "[]", "[]"
	case *ast.MapType:
		key, _ := webValue(v.KeyType, ns, longType, "")
		value, _ := webValue(v.ValueType, ns, longType, "")
		return "Map<" + key + ", " + value + ">", "new Map()"
	case *ast.CustomType:
		name := describe(v, ns).ts
		if v.ResolvedEnum == nil {
			return name, "new " + name + "()"
		}
		if def == "" && len(v.ResolvedEnum.Members) != 0 {
			def = v.ResolvedEnum.Members[0].Name
		}
		if def == "" {
			return name, "0"
		}
		return name, name + "." + def
	}
	w := describe(t, ns)
	if w.kind == "String" {
		return w.ts, QuoteJSString(UnwrapQuotedString(def))
	}
	if def == "" {
		def = w.initial
	}
	if w.kind == "Int64" && longType != "number" {
		return longType, longLiteral(def, longType)
	}
	return w.ts, def
}

func writeWebStruct(b *strings.Builder, ns string, s *ast.Struct, longType string, ts, decl, small bool) {
	if ts || decl {
		fmt.Fprintf(b, "export class %s {\n", s.Name)
	} else {
		fmt.Fprintf(b, "%s.%s = class {\n  constructor() {\n", ns, s.Name)
	}
	for _, field := range s.Fields {
		typ, init := webValue(field.Type, ns, longType, field.DefaultValue)
		switch {
		case decl:
			fmt.Fprintf(b, "  %s: %s;\n", field.Name, typ)
		case ts:
			fmt.Fprintf(b, "  %s: %s = %s;\n", field.Name, typ, init)
		default:
			fmt.Fprintf(b, "    this.%s = %s;\n", field.Name, init)
		}
	}
	if ts || decl {
		b.WriteString("}\n")
	} else if small {
		b.WriteString("  }\n};\n")
	} else {
		b.WriteString("  }\n  toObject() { return { ...this }; }\n};\n")
	}
}

// Ignore imports used only by RPC signatures. Such files may have no Web output.
func webReferences(namespaces []*ast.Namespace) map[string]bool {
	used := map[string]bool{}
	var visit func(ast.Type, string)
	visit = func(t ast.Type, ns string) {
		switch v := t.(type) {
		case *ast.CustomType:
			used[describe(v, ns).ts] = true
		case *ast.VectorType:
			visit(v.ElementType, ns)
		case *ast.MapType:
			visit(v.KeyType, ns)
			visit(v.ValueType, ns)
		}
	}
	for _, ns := range namespaces {
		for _, s := range ns.Structs {
			for _, field := range s.Fields {
				visit(field.Type, ns.Name)
			}
		}
		for _, c := range ns.Consts {
			visit(c.Type, ns.Name)
		}
	}
	return used
}

func usesWebModels(used map[string]bool, doc *ast.Document) bool {
	for _, ns := range doc.Namespaces {
		for _, s := range ns.Structs {
			if used[ns.Name+"."+s.Name] {
				return true
			}
		}
		for _, e := range ns.Enums {
			if used[ns.Name+"."+e.Name] {
				return true
			}
		}
	}
	return false
}
