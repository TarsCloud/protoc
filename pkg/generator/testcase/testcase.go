// Package testcase generates Tars benchmark requests and WebAdmin descriptions
// from the same linked IDL as the language generators.
package testcase

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
)

type Mode int

const (
	Benchmark Mode = iota
	JSON
	Web
)

type object map[string]any

// The benchmark type signature and value are distinct from WebAdmin's wire
// type, default value and example. In particular, unsigned types were promoted
// once by the parser and once more by the old benchmark formatter.
type sample struct {
	signature, value, kind string
	example, desc          any
}

var builtins = map[ast.BuiltinKind]sample{
	ast.KindVoid:   {"void", "", "void", nil, nil},
	ast.KindBool:   {"bool", "true", "bool", true, "false"},
	ast.KindByte:   {"byte", "0", "byte", 8, "0"},
	ast.KindShort:  {"short", "0", "short", 16, "0"},
	ast.KindInt:    {"int", "0", "int", 32, "0"},
	ast.KindLong:   {"long", "0", "long", 64, "0"},
	ast.KindFloat:  {"float", "0.0", "float", 1.01, "0"},
	ast.KindDouble: {"double", "0.00", "double", 2.000001, "0"},
	ast.KindString: {"string", "key", "string", "string", ""},
}

func defaultText(b *ast.BuiltinType, raw string) string {
	if b.Kind == ast.KindString {
		return strings.TrimSuffix(strings.TrimPrefix(raw, "\""), "\"")
	}
	if n, err := strconv.ParseInt(raw, 0, 64); err == nil {
		return strconv.FormatInt(n, 10)
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil {
		return strconv.FormatFloat(f, 'g', 6, 64)
	}
	return raw
}

func key(tag int, name, kind string) string {
	return strconv.Itoa(tag) + "_" + name + "_" + kind
}

// Each vector/map repeats its value twice. Bound expansion even for a valid
// IDL with a very deep chain of nested collections.
type expansion struct {
	remaining int
	active    map[*ast.Struct]bool
}

func (e *expansion) describe(t ast.Type, copies int) (sample, error) {
	e.remaining -= copies
	if e.remaining < 0 {
		return sample{}, i18n.Errorf("test case exceeds expansion limit", "测试用例超出展开限制")
	}
	switch t := t.(type) {
	case nil:
		return builtins[ast.KindVoid], nil
	case *ast.BuiltinType:
		s := builtins[t.Kind]
		if t.IsUnsigned && t.Kind >= ast.KindByte && t.Kind < ast.KindLong {
			s.signature = builtins[t.Kind+1].signature
			s.kind += "_u"
		}
		return s, nil
	case *ast.VectorType:
		v, err := e.describe(t.ElementType, copies*2)
		if err != nil {
			return sample{}, err
		}
		return sample{"vector<" + v.signature + ">", "<" + v.value + "," + v.value + ">", "vector",
			[]any{v.example, v.example}, object{"0_vector_" + v.kind: v.desc}}, nil
	case *ast.MapType:
		k, err := e.describe(t.KeyType, copies*2)
		if err != nil {
			return sample{}, err
		}
		v, err := e.describe(t.ValueType, copies*2)
		if err != nil {
			return sample{}, err
		}
		pair := k.value + "=" + v.value
		example := object{}
		if _, ok := t.KeyType.(*ast.BuiltinType); ok {
			example["key"] = v.example
		}
		return sample{"map<" + k.signature + "," + v.signature + ">", "[" + pair + "," + pair + "]", "map",
			example, object{"0_map_" + k.kind: k.desc, "1_map_" + v.kind: v.desc}}, nil
	case *ast.CustomType:
		if t.ResolvedKind == ast.ResolvedEnum {
			return sample{"int", "19", "int", "int32", "0"}, nil
		}
		st := t.ResolvedStruct
		if st == nil {
			return sample{}, i18n.Errorf("unresolved type %s", "无法解析类型 %s", t.Name)
		}
		if e.active[st] {
			return sample{}, i18n.Errorf("recursive test case type %s", "测试用例包含递归类型 %s", st.SID)
		}
		e.active[st] = true
		defer delete(e.active, st)
		fields := append([]*ast.Field(nil), st.Fields...)
		sort.Slice(fields, func(i, j int) bool { return fields[i].Tag < fields[j].Tag })
		var signatures, values []string
		example, desc := object{}, object{}
		previous := -1
		for _, field := range fields {
			s, err := e.describe(field.Type, copies)
			if err != nil {
				return sample{}, err
			}
			if field.Tag != previous+1 {
				rule := "optional"
				if field.IsRequired {
					rule = "require"
				}
				s.signature = fmt.Sprintf("%d %s %s", field.Tag, rule, s.signature)
			}
			previous = field.Tag
			if b, ok := field.Type.(*ast.BuiltinType); ok && field.HasDefault {
				s.desc = defaultText(b, field.DefaultValue)
			}
			signatures = append(signatures, s.signature)
			values = append(values, s.value)
			example[field.Name] = s.example
			desc[key(field.Tag, field.Name, s.kind)] = s.desc
		}
		return sample{"struct<" + strings.Join(signatures, ",") + ">", "<" + strings.Join(values, ",") + ">", "struct", example, desc}, nil
	}
	return sample{}, i18n.Errorf("unsupported test case type %T", "不支持的测试用例类型 %T", t)
}

func encode(v any) []byte {
	// Only fixed finite numbers, strings, booleans and acyclic maps/slices.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}

// Generate returns file basenames. The caller handles --web stdout mode.
func Generate(iface *ast.Interface, mode Mode) (map[string][]byte, error) {
	files := map[string][]byte{}
	web := object{}
	for _, op := range iface.Operations {
		e := expansion{remaining: 1 << 20, active: map[*ast.Struct]bool{}}
		var inTypes, outTypes, values []string
		in, out, inDesc, outDesc := object{}, object{}, object{}, object{}
		for i, p := range op.Params {
			if p.IsOut && mode != Web {
				continue
			}
			s, err := e.describe(p.Type, 1)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", iface.Name, op.Name, err)
			}
			label := key(i+1, p.Name, s.kind)
			if p.IsOut {
				outTypes = append(outTypes, s.signature)
				out[p.Name] = s.example
				outDesc[label] = s.desc
			} else {
				inTypes = append(inTypes, s.signature)
				values = append(values, s.value)
				in[p.Name] = s.example
				inDesc[label] = s.desc
			}
		}
		switch mode {
		case Benchmark:
			files[op.Name+".case"] = []byte(strings.Join(inTypes, "|") + "\n#### 隔离符 ####\n" + strings.Join(values, "\r\n") + "\n")
		case JSON:
			files[op.Name+".case"] = encode(in)
			files[op.Name+".desc"] = encode(inDesc)
		case Web:
			result, err := e.describe(op.ReturnType, 1)
			if err != nil {
				return nil, err
			}
			web[op.Name] = object{"funinput": in, "funoutput": out, "descinput": inDesc, "descoutput": outDesc,
				"rettype": result.signature, "funintpara": strings.Join(inTypes, "|"), "funintvals": strings.Join(values, "<br>"), "funoutpara": strings.Join(outTypes, "|")}
		}
	}
	if mode == Web {
		files[iface.Name+".json"] = encode(web)
	}
	return files, nil
}
