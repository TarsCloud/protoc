package compiler

import (
	"io/fs"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/lexer"
	"github.com/TarsCloud/protoc/pkg/parser"
)

// Descriptor sets bypass the IDL parser. Check the wire representation before
// converting it to an AST, including before comparing duplicate definitions.
func validateDescriptor(f *FileDescriptorData) error {
	if f == nil || !descriptorPath(f.Name) {
		return i18n.Errorf("invalid descriptor name", "无效的描述符名称")
	}
	invalid := func(field string) error {
		return i18n.Errorf("invalid descriptor %s in %q", "无效的描述符字段 %s（文件 %q）", field, f.Name)
	}
	for _, dep := range f.Dependencies {
		if !descriptorPath(dep) {
			return invalid("dependency")
		}
	}
	for _, ns := range f.Namespaces {
		if ns == nil || !lexer.IsIdentifier(ns.Name) {
			return invalid("namespace")
		}
		for _, c := range ns.Consts {
			if c == nil || !lexer.IsIdentifier(c.Name) || !descriptorType(c.Type, ns.Name, 0) || !descriptorLiteral(c.Value) {
				return invalid("constant")
			}
		}
		for _, e := range ns.Enums {
			if e == nil || !descriptorDeclaration(ns.Name, e.Name, e.SID) {
				return invalid("enum")
			}
			for _, m := range e.Members {
				if m == nil || !lexer.IsIdentifier(m.Name) {
					return invalid("enum member")
				}
			}
		}
		for _, s := range ns.Structs {
			if s == nil || !descriptorDeclaration(ns.Name, s.Name, s.SID) || !descriptorKeys(s.Keys) {
				return invalid("struct")
			}
			for _, field := range s.Fields {
				if field == nil || !lexer.IsIdentifier(field.Name) || !descriptorType(field.Type, ns.Name, 0) {
					return invalid("field")
				}
				if (field.HasDefault && !descriptorLiteral(field.DefaultValue)) || (!field.HasDefault && field.DefaultValue != "") {
					return invalid("field default")
				}
			}
		}
		for _, iface := range ns.Interfaces {
			if iface == nil || !lexer.IsIdentifier(iface.Name) {
				return invalid("interface")
			}
			for _, op := range iface.Operations {
				if op == nil || !lexer.IsIdentifier(op.Name) || !descriptorType(op.ReturnType, ns.Name, 0) {
					return invalid("operation")
				}
				for _, p := range op.Params {
					if p == nil || !lexer.IsIdentifier(p.Name) || !descriptorType(p.Type, ns.Name, 0) {
						return invalid("parameter")
					}
				}
			}
		}
		for _, key := range ns.KeyDecls {
			if key == nil || !descriptorKeys(strings.Split(key.StructName, "::")) || !descriptorKeys(key.Fields) {
				return invalid("key")
			}
		}
	}
	return nil
}

func descriptorPath(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "\\:\"'") && parser.ValidSourcePath(name)
}

func descriptorDeclaration(ns, name, sid string) bool {
	return lexer.IsIdentifier(name) && (sid == "" || sid == ns+"::"+name)
}

func descriptorKeys(keys []string) bool {
	for _, key := range keys {
		if !lexer.IsIdentifier(key) {
			return false
		}
	}
	return true
}

// The semantic pass checks literal types and constant references. Reject
// surrounding whitespace here so it validates exactly what generators see.
func descriptorLiteral(value string) bool {
	return value != "" && strings.TrimSpace(value) == value
}

func descriptorType(t *TypeRefData, ns string, depth int) bool {
	// Bound recursion for nested containers and cyclic in-memory type graphs.
	if t == nil || depth > 128 {
		return false
	}
	switch t.Kind {
	case "builtin":
		return t.Builtin == builtinKindToName(nameToBuiltinKind(t.Builtin))
	case "vector":
		return descriptorType(t.ElementType, ns, depth+1)
	case "map":
		return descriptorType(t.KeyType, ns, depth+1) && descriptorType(t.ValueType, ns, depth+1)
	case "custom":
		if !lexer.IsIdentifier(t.CustomTypeName) {
			return false
		}
		name := t.CustomTypeName
		if t.CustomNamespace != "" {
			if !descriptorKeys(strings.Split(t.CustomNamespace, "::")) {
				return false
			}
			ns = t.CustomNamespace
			name = ns + "::" + name
		}
		return t.CustomName == name && (t.ResolvedSID == "" || t.ResolvedSID == ns+"::"+t.CustomTypeName)
	default:
		return false
	}
}
