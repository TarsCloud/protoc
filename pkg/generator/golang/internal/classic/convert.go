// Package classic preserves TarsGo's source API using the shared tarsc descriptors.
package classic

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

type Options struct {
	Module           string
	TarsPath         string
	Imports          []string
	WithoutTrace     bool
	AddServant       bool
	ModuleCycle      bool
	ModuleUpper      bool
	JsonOmitEmpty    bool
	DispatchReporter bool
	Debug            bool
	E                bool
}

func Generate(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) (err error) {
	// The original emitter reports formatting errors by panic. Leave publication to tarsc.
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("tars2go: %v", v)
		}
	}()
	enabled := func(k string) bool { return req.Option(k, "false") == "true" }
	opt := &Options{
		Module:           req.Option("module", ""),
		TarsPath:         req.Option("tarsPath", "github.com/TarsCloud/TarsGo/tars"),
		Imports:          strings.Split(req.Option("imports", ""), ";"),
		WithoutTrace:     enabled("without-trace"),
		AddServant:       req.Option("add-servant", "true") == "true",
		ModuleCycle:      enabled("module-cycle"),
		ModuleUpper:      enabled("module-upper"),
		JsonOmitEmpty:    enabled("json-omitempty"),
		DispatchReporter: enabled("dispatch-reporter"),
		Debug:            enabled("debug"),
		E:                enabled("E"),
	}
	if req.File == nil {
		return i18n.Errorf("tars2go requires a linked file descriptor", "tars2go 需要已链接的文件描述符")
	}
	files := append([]*compiler.FileDescriptor{}, req.File.TransitiveDeps...)
	files = append(files, req.File)
	origins := map[string]string{}
	for _, f := range files {
		for _, n := range f.Document.Namespaces {
			for _, s := range n.Structs {
				origins[n.Name+"::"+s.Name] = stem(f.Name)
			}
			for _, e := range n.Enums {
				origins[n.Name+"::"+e.Name] = stem(f.Name)
			}
		}
	}
	for _, f := range files {
		linked := *req
		linked.File = f
		linked.Document = f.Document
		doc, err := linked.ResolvedDocument(true)
		if err != nil {
			return err
		}
		modules := map[string]*Module{}
		for _, n := range doc.Namespaces {
			m := modules[n.Name]
			if m == nil {
				m = &Module{Name: n.Name}
				modules[n.Name] = m
			}
			c := converter{opt, origins, n.Name, stem(f.Name), nil, nil}
			for _, e := range n.Enums {
				en := Enum{Name: e.Name}
				for _, x := range e.Members {
					en.Mb = append(en.Mb, EnumMember{Key: x.Name, Value: int32(x.Value)})
				}
				m.Enum = append(m.Enum, en)
			}
			for _, x := range n.Consts {
				t := c.typ(x.Type)
				val := x.Value
				if t.CType == EnumType && val != "" && !strings.ContainsAny(val[:1], "-0123456789") {
					parts := strings.Split(val, "::")
					val = (&GenGo{opt: opt}).genType(t) + "_" + UpperFirstLetter(parts[len(parts)-1])
				}
				m.Const = append(m.Const, Const{Name: x.Name, Type: t, Value: val})
			}
			for _, s := range n.Structs {
				c.reset()
				st := Struct{Name: s.Name, DependModule: c.deps, DependModuleWithJce: c.cycles}
				for _, x := range s.Fields {
					t := c.typ(x.Type)
					def := x.DefaultValue
					if x.HasDefault && t.CType == EnumType && def != "" && !strings.ContainsAny(def[:1], "-0123456789") {
						parts := strings.Split(def, "::")
						def = (&GenGo{opt: opt}).genType(t) + "_" + UpperFirstLetter(parts[len(parts)-1])
					}
					st.Mb = append(st.Mb, StructMember{Tag: int32(x.Tag), Require: x.IsRequired, Type: t, Key: x.Name, Default: def})
				}
				sort.Sort(StructMemberSorter(st.Mb))
				m.Struct = append(m.Struct, st)
			}
			for _, i := range n.Interfaces {
				c.reset()
				it := Interface{Name: i.Name, DependModule: c.deps, DependModuleWithJce: c.cycles}
				for _, op := range i.Operations {
					fn := Func{Name: op.Name}
					if op.ReturnType != nil && op.ReturnType.TypeName() != "void" {
						fn.HasRet = true
						fn.RetType = c.typ(op.ReturnType)
					}
					for _, p := range op.Params {
						fn.Args = append(fn.Args, Arg{Name: p.Name, IsOut: p.IsOut, Type: c.typ(p.Type)})
					}
					it.Funcs = append(it.Funcs, fn)
				}
				m.Interface = append(m.Interface, it)
			}
		}
		for _, m := range modules {
			g := GenGo{opt: opt, module: m, source: f.Name, ProtoName: stem(f.Name), ctx: ctx}
			g.genAll()
		}
	}
	return nil
}

func stem(s string) string { return strings.TrimSuffix(path.Base(s), path.Ext(s)) }

type converter struct {
	opt      *Options
	origins  map[string]string
	ns, file string
	deps     map[string]bool
	cycles   map[string]string
}

func (c *converter) reset() { c.deps = map[string]bool{}; c.cycles = map[string]string{} }
func (c *converter) typ(t ast.Type) *VarType {
	switch v := t.(type) {
	case *ast.BuiltinType:
		kind := v.Kind
		if v.IsUnsigned && kind >= ast.KindShort && kind <= ast.KindLong {
			kind--
		}
		return &VarType{Type: []Type{Name, TBool, TByte, TShort, TInt, TLong, TFloat, TDouble, TString}[kind], Unsigned: v.IsUnsigned}
	case *ast.VectorType:
		a := &VarType{Type: TVector, TypeK: c.typ(v.ElementType)}
		if v.IsArray {
			a.Type = TArray
			a.TypeL = int64(v.ArraySize)
		}
		return a
	case *ast.MapType:
		return &VarType{Type: TMap, TypeK: c.typ(v.KeyType), TypeV: c.typ(v.ValueType)}
	case *ast.CustomType:
		name := v.TypeName_
		mod := v.Namespace
		if mod == "" {
			mod = c.ns
		}
		file := c.origins[mod+"::"+name]
		if c.opt.ModuleCycle && (mod != c.ns || file != c.file) {
			if c.opt.ModuleUpper {
				mod = UpperFirstLetter(mod)
			}
			alias := file + "_" + mod
			c.cycles[alias] = file
			name = alias + "::" + name
		} else if mod != c.ns {
			if c.opt.ModuleUpper {
				mod = UpperFirstLetter(mod)
			}
			c.deps[mod] = true
			name = mod + "::" + name
		}
		k := StructType
		if v.ResolvedKind == ast.ResolvedEnum || v.ResolvedEnum != nil {
			k = EnumType
		}
		return &VarType{Type: Name, TypeSt: name, CType: k}
	}
	panic(fmt.Sprintf("unsupported type %T", t))
}
