package objc

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

type v2Generator struct {
	prefix, header   string
	noNamespace, arc bool
}

func (g v2Generator) name(ns, id string) string {
	if g.noNamespace {
		return id
	}
	if g.prefix != "" {
		return g.prefix + id
	}
	return ns + id
}

type v2Type struct {
	spelling, descriptor string
}

func (t v2Type) boxed() string {
	if strings.HasSuffix(t.spelling, "*") {
		return t.spelling
	}
	return "NSNumber*"
}

var v2Scalars = map[ast.BuiltinKind]string{
	ast.KindBool: "TarsBool", ast.KindByte: "TarsInt8", ast.KindShort: "TarsInt16", ast.KindInt: "TarsInt32", ast.KindLong: "TarsInt64", ast.KindFloat: "TarsFloat", ast.KindDouble: "TarsDouble",
}

// JV2_PROP_EX embeds the container shape in the Objective-C property name.
// M is followed by the two-digit length of the key descriptor, then key and value.
func (g v2Generator) typ(t ast.Type, refs map[string]bool) (v2Type, error) {
	switch v := t.(type) {
	case *ast.BuiltinType:
		if v.Kind == ast.KindString {
			return v2Type{"NSString*", "ONSString"}, nil
		}
		typ := v2Scalars[v.Kind]
		if v.IsUnsigned {
			typ = map[ast.BuiltinKind]string{ast.KindShort: "TarsUInt8", ast.KindInt: "TarsUInt16", ast.KindLong: "TarsUInt32"}[v.Kind]
		}
		return v2Type{typ, "ONSNumber"}, nil
	case *ast.CustomType:
		ns, local, _ := strings.Cut(v.ResolvedSID, "::")
		name := g.name(ns, local)
		refs[name] = v.ResolvedKind == ast.ResolvedStruct
		if v.ResolvedKind == ast.ResolvedEnum {
			return v2Type{name, "ONSNumber"}, nil
		}
		return v2Type{name + "*", "O" + name}, nil
	case *ast.VectorType:
		if b, ok := v.ElementType.(*ast.BuiltinType); ok && b.Kind == ast.KindByte {
			return v2Type{"NSData*", "ONSData"}, nil
		}
		elem, err := g.typ(v.ElementType, refs)
		if err != nil {
			return v2Type{}, err
		}
		return v2Type{"NSArray<" + elem.boxed() + ">*", "V" + elem.descriptor}, nil
	case *ast.MapType:
		k, err := g.typ(v.KeyType, refs)
		if err != nil {
			return v2Type{}, err
		}
		if len(k.descriptor) > 99 {
			return v2Type{}, i18n.Errorf("TarsObjectV2 map key descriptor too long: %s", "TarsObjectV2 映射键描述符过长: %s", k.descriptor)
		}
		val, err := g.typ(v.ValueType, refs)
		if err != nil {
			return v2Type{}, err
		}
		return v2Type{"NSDictionary<" + k.boxed() + ", " + val.boxed() + ">*", fmt.Sprintf("M%02d%s%s", len(k.descriptor), k.descriptor, val.descriptor)}, nil
	}
	return v2Type{}, i18n.Errorf("unsupported Objective-C type %T", "不支持的 Objective-C 类型 %T", t)
}

func (t v2Type) initial(f *ast.Field, value string) string {
	if v, ok := f.Type.(*ast.CustomType); ok && v.ResolvedKind == ast.ResolvedEnum && f.HasDefault {
		if _, err := strconv.ParseInt(value, 0, 64); err == nil {
			return value
		}
		return t.spelling + "_" + value[strings.LastIndex(value, ":")+1:]
	}
	switch t.spelling {
	case "NSString*":
		if len(value) <= 2 {
			return "DefaultTarsString"
		}
		return "@" + strconv.Quote(value[1:len(value)-1])
	case "TarsBool":
		if value == "true" {
			return "YES"
		}
		return "NO"
	}
	if _, ok := f.Type.(*ast.BuiltinType); ok && value != "" && value != "0" {
		return value
	}
	if !f.IsRequired {
		return ""
	}
	switch t.descriptor[0] {
	case 'M':
		return "DefaultTarsDictionary"
	case 'V':
		return "DefaultTarsArray"
	}
	if t.spelling == "NSData*" {
		return "DefaultTarsData"
	}
	if strings.HasSuffix(t.spelling, "*") {
		return "[" + strings.TrimSuffix(t.spelling, "*") + " object]"
	}
	return ""
}

func (g v2Generator) model(req *compiler.GenerateRequest, ns string, s *ast.Struct) (string, string, error) {
	name := g.name(ns, s.Name)
	refs := map[string]bool{}
	var h, m, props, synth, init, cleanup, defaults strings.Builder
	for _, f := range s.Fields {
		typ, err := g.typ(f.Type, refs)
		if err != nil {
			return "", "", err
		}
		opt := "o"
		if f.IsRequired {
			opt = "r"
		}
		macro := fmt.Sprintf("JV2_PROP_NM(%s,%d,%s)", opt, f.Tag, f.Name)
		if typ.descriptor[0] == 'V' || typ.descriptor[0] == 'M' {
			macro = fmt.Sprintf("JV2_PROP_EX(%s,%d,%s,%s)", opt, f.Tag, f.Name, typ.descriptor)
		}
		attr := "assign"
		if strings.HasSuffix(typ.spelling, "*") {
			attr = "retain"
			fmt.Fprintf(&cleanup, "    JV2_PROP(%s) = nil;\n", f.Name)
		}
		setter := "set" + strings.ToUpper(f.Name[:1]) + f.Name[1:] + ":"
		fmt.Fprintf(&props, "@property (nonatomic, %s, JV2_PROP_GS_V2(%s,%s)) %s %s;\n", attr, f.Name, setter, typ.spelling, macro)
		fmt.Fprintf(&synth, "@synthesize %s;\n", macro)
		value, err := req.ResolveLiteral(ns, f.DefaultValue)
		if err != nil {
			return "", "", err
		}
		v := typ.initial(f, value)
		if !f.IsRequired && (typ.descriptor == "ONSNumber" || typ.descriptor == "ONSString") {
			boxed := v
			if typ.descriptor == "ONSNumber" {
				if boxed == "" {
					boxed = "0"
				}
				boxed = "@((" + typ.spelling + ")(" + boxed + "))"
			}
			fmt.Fprintf(&defaults, "        @%d: %s,\n", f.Tag, boxed)
		}
		if v != "" {
			fmt.Fprintf(&init, "        JV2_PROP(%s) = %s;\n", f.Name, v)
		}
	}
	delete(refs, name)
	var imports []string
	for n := range refs {
		imports = append(imports, n)
	}
	sort.Strings(imports)
	h.WriteString("#import \"TarsObjectV2.h\"\n")
	for _, n := range imports {
		fmt.Fprintf(&h, "#import \"%s%s.h\"\n", g.header, n)
	}
	fmt.Fprintf(&h, "\n@interface %s : TarsObjectV2\n%s@end\n", name, props.String())
	fmt.Fprintf(&m, "#import \"%s.h\"\n\n@implementation %s\n%s\n", name, name, synth.String())
	fmt.Fprintf(&m, "+ (void)initialize {\n    if (self == [%s class]) {\n", name)
	for _, n := range imports {
		if refs[n] {
			fmt.Fprintf(&m, "        [%s initialize];\n", n)
		}
	}
	m.WriteString("        [super initialize];\n    }\n}\n")
	if defaults.Len() > 0 {
		fmt.Fprintf(&m, "+ (NSDictionary *)tarsOptionalDefaults {\n    return @{\n%s    };\n}\n", defaults.String())
	}
	fmt.Fprintf(&m, "- (id)init {\n    if ((self = [super init])) {\n%s    }\n    return self;\n}\n", init.String())
	if !g.arc {
		fmt.Fprintf(&m, "- (void)dealloc {\n%s    [super dealloc];\n}\n", cleanup.String())
	}
	fmt.Fprintf(&m, "+ (NSString*)tarsType { return @\"%s.%s\"; }\n@end\n", ns, s.Name)
	return h.String(), m.String(), nil
}

func v2Enum(name string, e *ast.Enum) (string, string) {
	var h, m strings.Builder
	h.WriteString("#import \"TarsObjectV2.h\"\n\nenum {\n")
	for _, v := range e.Members {
		fmt.Fprintf(&h, "    %s_%s = %d,\n", name, v.Name, v.Value)
	}
	fmt.Fprintf(&h, "};\n#define %s NSInteger\n#if TARSV2_ENUM_ETOS_AND_STOE_SUPPORTED\n@interface %sHelper : TarsEnumHelper\n+ (NSString *)etos:(%s)e;\n+ (%s)stoe:(NSString *)s;\n@end\n#endif\n", name, name, name, name)
	fmt.Fprintf(&m, "#import \"%s.h\"\n#if TARSV2_ENUM_ETOS_AND_STOE_SUPPORTED\n@implementation %sHelper\n+ (NSString *)etos:(%s)e {\n", name, name, name)
	for _, v := range e.Members {
		fmt.Fprintf(&m, "    if (e == %s_%s) return @\"%s_%s\";\n", name, v.Name, name, v.Name)
	}
	fmt.Fprintf(&m, "    return @\"\";\n}\n+ (%s)stoe:(NSString *)s {\n", name)
	for _, v := range e.Members {
		fmt.Fprintf(&m, "    if (isTarsEnumStringEqual(s, @\"%s_%s\")) return %s_%s;\n", name, v.Name, name, v.Name)
	}
	m.WriteString("    return NSIntegerMin;\n}\n@end\n#endif\n")
	return h.String(), m.String()
}

var v2Prefix = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)

func generateV2(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) error {
	g := v2Generator{prefix: req.Option("with-namespace", ""), noNamespace: req.BoolOption("nonamespace", false), arc: req.BoolOption("arc", false)}
	header := strings.TrimSuffix(req.Option("header", ""), "/")
	if strings.ContainsAny(header, "\"\r\n") {
		return i18n.Errorf("invalid Objective-C header prefix", "无效的 Objective-C 头文件前缀")
	}
	if header != "" {
		g.header = header + "/"
	}
	if g.prefix != "" && (!v2Prefix.MatchString(g.prefix) || g.noNamespace) {
		return i18n.Errorf("invalid or conflicting Objective-C namespace %q", "Objective-C 命名空间 %q 无效或存在冲突", g.prefix)
	}
	emit := func(name, h, m string) error {
		if err := ctx.WriteFile(name+".h", []byte(h)); err != nil {
			return err
		}
		return ctx.WriteFile(name+".m", []byte(m))
	}
	for _, ns := range req.Document.Namespaces {
		for _, e := range ns.Enums {
			name := g.name(ns.Name, e.Name)
			h, m := v2Enum(name, e)
			if err := emit(name, h, m); err != nil {
				return err
			}
		}
		for _, s := range ns.Structs {
			h, m, err := g.model(req, ns.Name, s)
			if err != nil {
				return err
			}
			if err := emit(g.name(ns.Name, s.Name), h, m); err != nil {
				return err
			}
		}
	}
	return nil
}
