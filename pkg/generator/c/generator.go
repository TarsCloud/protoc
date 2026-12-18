// Package c emits codecs for the TarsTup Tars_c.h runtime.
package c

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

func NewCodeGenerator() compiler.CodeGenerator {
	return &compiler.FuncGenerator{
		LangName: "c", LangDescription: "C 数据类型和 TUP 编解码（无 RPC）", LangFileExt: ".h/.c",
		Features: compiler.FeatureDescriptorPool, GenerateFunc: generate,
	}
}

type ctype struct {
	name      string // C type, without the pointer
	codec     string // stream function suffix
	wire      string // runtime type descriptor used in JArray and JMapWrapper
	allocator string // nonempty for owned pointer fields
}

var scalar = map[ast.BuiltinKind]ctype{
	ast.KindBool: {"Bool", "Bool", "bool", ""}, ast.KindByte: {"Char", "Char", "char", ""},
	ast.KindShort: {"Short", "Short", "short", ""}, ast.KindInt: {"Int32", "Int32", "int32", ""},
	ast.KindLong: {"Int64", "Int64", "int64", ""}, ast.KindFloat: {"Float", "Float", "float", ""},
	ast.KindDouble: {"Double", "Double", "double", ""}, ast.KindString: {"JString", "String", "string", "JString_new()"},
}

func describe(t ast.Type) ctype {
	switch v := t.(type) {
	case *ast.BuiltinType:
		c := scalar[v.Kind]
		if v.IsUnsigned {
			// The parser promotes unsigned byte, short and int by one width.
			switch v.Kind {
			case ast.KindShort:
				c.name = "UInt8"
			case ast.KindInt:
				c.name = "UInt16"
			case ast.KindLong:
				c.name = "UInt32"
			}
			c.codec = c.name
		}
		return c
	case *ast.CustomType:
		name := strings.ReplaceAll(v.ResolvedSID, "::", "_")
		if v.ResolvedKind == ast.ResolvedEnum {
			return ctype{"Int32", "Int32", name, ""}
		}
		return ctype{name, "Struct", strings.ReplaceAll(v.ResolvedSID, "::", "."), name + "_new()"}
	case *ast.VectorType:
		elem := describe(v.ElementType).wire
		if elem == "char" {
			return ctype{"JString", "VectorChar", "list<char>", "JString_new()"}
		}
		end := ">"
		if strings.HasSuffix(elem, ">") {
			end = " >"
		}
		return ctype{"JArray", "Vector", "list<" + elem + end, fmt.Sprintf("JArray_new(%q)", elem)}
	case *ast.MapType:
		k, val := describe(v.KeyType).wire, describe(v.ValueType).wire
		return ctype{"JMapWrapper", "Map", "map<" + k + "," + val + ">", fmt.Sprintf("JMapWrapper_new(%q, %q)", k, val)}
	}
	return ctype{}
}

type member struct {
	*ast.Field
	ctype
	initial string
	enum    bool
}

// Direct struct fields are eagerly allocated by _init. Containers do not
// allocate their elements until decode, so only direct cycles are invalid.
func checkCycles(s *ast.Struct, state map[*ast.Struct]int) error {
	if state[s] == 1 {
		return i18n.Errorf("C codec cannot eagerly allocate recursive struct %s", "C 编解码器不能预先分配递归结构体 %s", s.Name)
	}
	if state[s] == 2 {
		return nil
	}
	state[s] = 1
	for _, f := range s.Fields {
		if ct, ok := f.Type.(*ast.CustomType); ok && ct.ResolvedStruct != nil {
			if err := checkCycles(ct.ResolvedStruct, state); err != nil {
				return err
			}
		}
	}
	state[s] = 2
	return nil
}

func members(req *compiler.GenerateRequest, ns string, s *ast.Struct) ([]member, error) {
	var result []member
	for _, f := range s.Fields {
		m := member{Field: f, ctype: describe(f.Type), initial: "0"}
		if m.name == "" || f.Tag < 0 || f.Tag > 255 {
			return nil, i18n.Errorf("unsupported C field %s.%s (tag %d)", "不支持的 C 字段 %s.%s（标签 %d）", s.Name, f.Name, f.Tag)
		}
		if f.Name == "className" || f.Name == "writeTo" || f.Name == "readFrom" {
			return nil, i18n.Errorf("field %s.%s conflicts with the TUP C ABI", "字段 %s.%s 与 TUP C ABI 冲突", s.Name, f.Name)
		}
		if ct, ok := f.Type.(*ast.CustomType); ok {
			m.enum = ct.ResolvedKind == ast.ResolvedEnum
		}
		if f.HasDefault {
			value, err := req.ResolveLiteral(ns, f.DefaultValue)
			if err != nil {
				return nil, err
			}
			m.initial = value
		}
		if m.codec == "String" {
			value := ""
			if f.HasDefault {
				if len(m.initial) < 2 || m.initial[0] != '"' {
					return nil, i18n.Errorf("expected string literal for %s.%s", "%s.%s 应为字符串字面量", s.Name, f.Name)
				}
				value = m.initial[1 : len(m.initial)-1]
			}
			m.initial = strconv.Quote(value)
		} else if m.enum {
			if f.HasDefault {
				name, err := req.ResolveDefault(ns, f.Type, f.DefaultValue)
				if err != nil {
					return nil, err
				}
				ct := f.Type.(*ast.CustomType)
				m.initial = strings.ReplaceAll(ct.ResolvedSID, "::", "_") + "_" + name
			}
		}
		result = append(result, m)
	}
	return result, nil
}

func (m member) guard() string {
	field := "obj->" + m.Name
	if m.IsRequired || m.enum {
		return ""
	}
	switch m.codec {
	case "Struct", "VectorChar":
		return ""
	case "Vector", "Map":
		return m.name + "_size(" + field + ") > 0"
	case "String":
		return fmt.Sprintf("JString_size(%s) != sizeof(%s)-1 || memcmp(JString_data(%s), %s, sizeof(%s)-1) != 0", field, m.initial, field, m.initial, m.initial)
	default:
		return field + " != " + m.initial
	}
}

type code struct{ strings.Builder }

func (b *code) line(format string, args ...any) { fmt.Fprintf(&b.Builder, format+"\n", args...) }

func model(h, c *code, name, class string, fields []member, check bool) {
	h.line("struct %s {", name)
	h.line("    char *className;")
	h.line("    Int32 (*writeTo)(const %s *, TarsOutputStream *);", name)
	h.line("    Int32 (*readFrom)(%s *, TarsInputStream *);", name)
	for _, m := range fields {
		ptr := ""
		if m.allocator != "" {
			ptr = "*"
		}
		h.line("    %s %s%s;", m.name, ptr, m.Name)
	}
	h.line("};")
	h.line("Int32 %s_writeTo(const %s *, TarsOutputStream *);", name, name)
	h.line("Int32 %s_readFrom(%s *, TarsInputStream *);", name, name)
	h.line("Int32 %s_init(%s *);", name, name)
	h.line("%s *%s_new(void);", name, name)
	h.line("void %s_del(%s **);\n", name, name)

	wire := append([]member(nil), fields...)
	sort.SliceStable(wire, func(i, j int) bool { return wire[i].Tag < wire[j].Tag })
	c.line("Int32 %s_writeTo(const %s *obj, TarsOutputStream *os) {", name, name)
	c.line("    Int32 rc = TARS_SUCCESS;")
	for _, m := range wire {
		indent := "    "
		if guard := m.guard(); check && guard != "" {
			c.line("    if (%s) {", guard)
			indent += "    "
		}
		c.line("%src = TarsOutputStream_write%s(os, obj->%s, %d);", indent, m.codec, m.Name, m.Tag)
		c.line("%sif (rc != TARS_SUCCESS) return rc;", indent)
		if indent != "    " {
			c.line("    }")
		}
	}
	c.line("    return rc;\n}\n")
	c.line("Int32 %s_readFrom(%s *obj, TarsInputStream *is) {", name, name)
	c.line("    Int32 rc = TARS_SUCCESS;")
	for _, m := range wire {
		addr := "&"
		if m.allocator != "" {
			addr = ""
		}
		// Optional scalar readers can leave the destination untouched or zero it.
		// Resolve absence before reading so both paths restore the IDL default.
		if !m.IsRequired && (m.allocator == "" || m.codec == "String") {
			c.line("    if (TarsInputStream_skipToTag(is, %d) == TARS_SUCCESS) {", m.Tag)
			c.line("        rc = TarsInputStream_read%s(is, %sobj->%s, %d, true);", m.codec, addr, m.Name, m.Tag)
			c.line("    } else {")
			if m.codec == "String" {
				c.line("        rc = JString_assign(obj->%s, %s, sizeof(%s)-1);", m.Name, m.initial, m.initial)
			} else {
				c.line("        obj->%s = %s;", m.Name, m.initial)
			}
			c.line("    }")
		} else {
			c.line("    rc = TarsInputStream_read%s(is, %sobj->%s, %d, %t);", m.codec, addr, m.Name, m.Tag, m.IsRequired)
		}
		c.line("    if (rc != TARS_SUCCESS) return rc;")
	}
	c.line("    return rc;\n}\n")

	c.line("static void %s_release_fields(%s *obj) {", name, name)
	for _, m := range fields {
		if m.allocator != "" {
			c.line("    if (obj->%s) %s_del(&obj->%s);", m.Name, m.name, m.Name)
		}
	}
	c.line("    if (obj->className) { TarsFree(obj->className); }\n}\n")
	c.line("void %s_del(%s **handle) {", name, name)
	c.line("    if (!handle || !*handle) return;")
	c.line("    %s_release_fields(*handle);", name)
	c.line("    TarsFree(*handle);\n    *handle = NULL;\n}\n")

	c.line("Int32 %s_init(%s *obj) {", name, name)
	c.line("    if (!obj) return TARS_MALLOC_ERROR;")
	c.line("    memset(obj, 0, sizeof(*obj));")
	c.line("    obj->writeTo = %s_writeTo;\n    obj->readFrom = %s_readFrom;", name, name)
	c.line("    obj->className = TarsMalloc(sizeof(%q));", class)
	c.line("    if (!obj->className) goto fail;")
	c.line("    memcpy(obj->className, %q, sizeof(%q));", class, class)
	for _, m := range fields {
		if m.allocator != "" {
			c.line("    obj->%s = %s;", m.Name, m.allocator)
			c.line("    if (!obj->%s) goto fail;", m.Name)
			if m.codec == "String" {
				c.line("    if (JString_assign(obj->%s, %s, sizeof(%s)-1) != TARS_SUCCESS) goto fail;", m.Name, m.initial, m.initial)
			}
		} else if m.initial != "0" {
			c.line("    obj->%s = %s;", m.Name, m.initial)
		}
	}
	c.line("    return TARS_SUCCESS;\nfail:")
	c.line("    %s_release_fields(obj);", name)
	c.line("    memset(obj, 0, sizeof(*obj));\n    return TARS_MALLOC_ERROR;\n}\n")
	c.line("%s *%s_new(void) {", name, name)
	c.line("    %s *obj = TarsMalloc(sizeof(*obj));", name)
	c.line("    if (!obj) return NULL;")
	c.line("    if (%s_init(obj) != TARS_SUCCESS) { TarsFree(obj); return NULL; }", name)
	c.line("    return obj;\n}\n")
}

func generate(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) error {
	if err := req.ValidateFlatNames(); err != nil {
		return err
	}
	prefix := req.Option("header", "")
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	check, err := strconv.ParseBool(req.Option("check-default", "true"))
	if err != nil {
		return i18n.Errorf("invalid C check-default: %w", "无效的 C check-default: %w", err)
	}
	var h, c code
	guard := compiler.HeaderGuard("C", req.BaseName, req.Document)
	h.line("// Generated by tarsc.\n#ifndef %s\n#define %s\n#include \"Tars_c.h\"", guard, guard)
	for _, inc := range req.Document.Includes {
		h.line("#include %q", prefix+strings.TrimSuffix(filepath.Base(inc), filepath.Ext(inc))+".h")
	}
	c.line("// Generated by tarsc.\n#include %q\n", prefix+req.BaseName+".h")
	for _, ns := range req.Document.Namespaces {
		for _, e := range ns.Enums {
			h.line("enum %s_%s {", ns.Name, e.Name)
			for _, m := range e.Members {
				full := ns.Name + "_" + e.Name + "_" + m.Name
				h.line("    %s = %d,", full, m.Value)
				// Existing code can use the first short spelling in a translation
				// unit. Generated code always uses the qualified spelling.
				if !req.BoolOption("enum_prefix", false) {
					h.line("#ifndef TARSC_C_ENUM_%s", m.Name)
					h.line("#define TARSC_C_ENUM_%s", m.Name)
					h.line("    %s = %s,", m.Name, full)
					h.line("#endif")
				}
			}
			h.line("};")
		}
		for _, s := range ns.Structs {
			n := ns.Name + "_" + s.Name
			h.line("typedef struct %s %s;", n, n)
		}
	}
	state := make(map[*ast.Struct]int)
	for _, ns := range req.Document.Namespaces {
		for _, s := range ns.Structs {
			if err := checkCycles(s, state); err != nil {
				return err
			}
			fields, err := members(req, ns.Name, s)
			if err != nil {
				return err
			}
			model(&h, &c, ns.Name+"_"+s.Name, ns.Name+"."+s.Name, fields, check)
		}
	}
	h.line("#endif")
	if err := req.WriteSource(ctx, req.BaseName+".h", []byte(h.String())); err != nil {
		return err
	}
	return req.WriteSource(ctx, req.BaseName+".c", []byte(c.String()))
}
