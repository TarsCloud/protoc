/**
 * Tencent is pleased to support the open source community by making Tars available.
 *
 * Copyright (C) 2016THL A29 Limited, a Tencent company. All rights reserved.
 *
 * Licensed under the BSD 3-Clause License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 * https://opensource.org/licenses/BSD-3-Clause
 */

// Package python generates Python code from Tars IDL
package python

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

// Generator generates Python code
type Generator struct {
	baseDir string
	flat    bool
	prefix  string
}

// NewGenerator creates a new Python generator
func NewGenerator(baseDir string) *Generator {
	return &Generator{baseDir: baseDir}
}

// NewCodeGenerator returns a compiler.CodeGenerator for Python.
func NewCodeGenerator() compiler.CodeGenerator {
	return &compiler.FuncGenerator{
		LangName:        "python",
		LangAliases:     []string{"py"},
		LangDescription: "Python 代码",
		LangFileExt:     ".py",
		GenerateFunc: func(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) error {
			g := NewGenerator("")
			g.flat = req.Option("layout", "") == "flat"
			if prefix := req.Option("import_prefix", ""); prefix != "" {
				if !regexp.MustCompile(`^[a-zA-Z_]\w*(\.[a-zA-Z_]\w*)*$`).MatchString(prefix) {
					return fmt.Errorf("invalid Python import prefix %q", prefix)
				}
				g.prefix = prefix + "."
			}
			return g.render(ctx, req)
		},
	}
}

func (g *Generator) generateEnum(e *ast.Enum) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("class %s:\n", e.Name))

	for _, m := range e.Members {
		sb.WriteString(fmt.Sprintf("    %s = %d\n", m.Name, m.Value))
	}

	return sb.String()
}

func (g *Generator) generateConst(c *ast.Const) string {
	return fmt.Sprintf("%s = %s\n", c.Name, g.formatDefault(c.Type, c.Value))
}

func (g *Generator) makeDataType(t ast.Type) string {
	switch v := t.(type) {
	case *ast.BuiltinType:
		switch v.Kind {
		case ast.KindBool:
			return "tarscore.boolean"
		case ast.KindString:
			return "tarscore.string"
		case ast.KindByte:
			return "tarscore.int8"
		case ast.KindShort:
			if v.IsUnsigned {
				return "tarscore.uint8"
			}
			return "tarscore.int16"
		case ast.KindInt:
			if v.IsUnsigned {
				return "tarscore.uint16"
			}
			return "tarscore.int32"
		case ast.KindLong:
			if v.IsUnsigned {
				return "tarscore.uint32"
			}
			return "tarscore.int64"
		case ast.KindFloat:
			return "tarscore.float"
		case ast.KindDouble:
			return "tarscore.double"
		}
	case *ast.VectorType:
		if bt, ok := v.ElementType.(*ast.BuiltinType); ok && bt.Kind == ast.KindByte {
			return "tarscore.bytes"
		}
		return fmt.Sprintf("tarscore.vctclass(%s)", g.makeDataType(v.ElementType))
	case *ast.MapType:
		return fmt.Sprintf("tarscore.mapclass(%s, %s)", g.makeDataType(v.KeyType), g.makeDataType(v.ValueType))
	case *ast.CustomType:
		if v.ResolvedKind == ast.ResolvedEnum {
			return "tarscore.int32"
		}
		return v.TypeName_
	}
	return "tarscore.int32"
}

func (g *Generator) getDefault(f *ast.Field, structName string) string {
	if f.HasDefault && f.DefaultValue != "" {
		if v, ok := f.Type.(*ast.CustomType); ok && v.ResolvedKind == ast.ResolvedEnum {
			value := f.DefaultValue
			if !strings.ContainsAny(value[:1], "0123456789-") {
				parts := strings.Split(value, "::")
				return v.TypeName_ + "." + parts[len(parts)-1]
			}
		}
		return g.formatDefault(f.Type, f.DefaultValue)
	}

	switch v := f.Type.(type) {
	case *ast.BuiltinType:
		switch v.Kind {
		case ast.KindBool:
			return "False"
		case ast.KindString:
			return "\"\""
		case ast.KindByte, ast.KindShort, ast.KindInt, ast.KindLong:
			return "0"
		case ast.KindFloat, ast.KindDouble:
			return "0.0"
		}
	case *ast.VectorType:
		if bt, ok := v.ElementType.(*ast.BuiltinType); ok && bt.Kind == ast.KindByte {
			return "bytes()"
		}
		return fmt.Sprintf("%s.vctcls_%s()", structName, f.Name)
	case *ast.MapType:
		return fmt.Sprintf("%s.mapcls_%s()", structName, f.Name)
	case *ast.CustomType:
		if v.ResolvedKind == ast.ResolvedEnum {
			return "0"
		}
		return v.TypeName_ + "()"
	}
	return "None"
}

func (g *Generator) formatDefault(t ast.Type, value string) string {
	switch v := t.(type) {
	case *ast.BuiltinType:
		switch v.Kind {
		case ast.KindBool:
			if value == "true" {
				return "True"
			}
			return "False"
		case ast.KindString:
			return value
		default:
			return value
		}
	}
	return value
}

//go:embed struct.py.tmpl
var structCode string

//go:embed rpc.py.tmpl
var rpcCode string

func (g *Generator) Generate(doc *ast.Document, baseName string) error {
	ctx := compiler.NewGeneratorContext(false)
	if err := g.render(ctx, &compiler.GenerateRequest{Document: doc, BaseName: baseName, OutputTarget: g.baseDir}); err != nil {
		return err
	}
	return ctx.FlushToDir(g.baseDir)
}

func (g *Generator) render(ctx *compiler.GeneratorContext, req *compiler.GenerateRequest) error {
	groups := map[string][]*ast.Namespace{}
	for _, ns := range req.Document.Namespaces {
		dir := ns.Name
		if g.flat {
			dir = ""
		}
		groups[dir] = append(groups[dir], ns)
	}
	for dir, namespaces := range groups {
		var b strings.Builder
		b.WriteString("# Generated by tarsc. Do not edit.\nimport json\n")
		fmt.Fprintf(&b, "from %stars.core import tarscore, tarsconst\n", g.prefix)
		rpc := false
		for _, n := range namespaces {
			rpc = rpc || len(n.Interfaces) > 0
		}
		if rpc {
			fmt.Fprintf(&b, "from %stars.kernel import Helper, Servant, ServantProxy, ServantProxyCallback\n", g.prefix)
		}
		if req.File != nil {
			for _, dep := range req.File.Dependencies {
				base := strings.TrimSuffix(filepath.Base(dep.Name), filepath.Ext(dep.Name))
				if g.flat {
					fmt.Fprintf(&b, "from .%s import *\n", base)
					continue
				}
				for _, ns := range dep.Document.Namespaces {
					fmt.Fprintf(&b, "from %s.%s import *\n", ns.Name, base)
				}
			}
		} else {
			for _, inc := range req.Document.Includes {
				fmt.Fprintf(&b, "from .%s import *\n", strings.TrimSuffix(filepath.Base(inc), filepath.Ext(inc)))
			}
		}
		b.WriteString("\n" + structCode)
		if rpc {
			b.WriteString(rpcCode)
		}
		for _, n := range namespaces {
			for _, e := range n.Enums {
				b.WriteString(g.generateEnum(e) + "\n")
			}
			for _, c := range n.Consts {
				b.WriteString(g.generateConst(c))
			}
			for _, s := range n.Structs {
				fmt.Fprintf(&b, "\nclass %s(_Struct):\n    __tars_class__ = %q\n", s.Name, n.Name+"."+s.Name)
			}
		}
		// Bind fields after all classes exist, including forward references.
		for _, n := range namespaces {
			for _, s := range n.Structs {
				fields := append([]*ast.Field(nil), s.Fields...)
				sort.SliceStable(fields, func(i, j int) bool { return fields[i].Tag < fields[j].Tag })
				var rows strings.Builder
				for _, f := range fields {
					typ := g.makeDataType(f.Type)
					if strings.HasPrefix(typ, "tarscore.vctclass") || strings.HasPrefix(typ, "tarscore.mapclass") {
						prefix := "vctcls_"
						if strings.HasPrefix(typ, "tarscore.mapclass") {
							prefix = "mapcls_"
						}
						varName := s.Name + "." + prefix + f.Name
						fmt.Fprintf(&b, "%s = %s\n", varName, typ)
						typ = varName
					}
					required := "False"
					if f.IsRequired {
						required = "True"
					}
					fmt.Fprintf(&rows, "    (%q, %s, %d, %s, lambda: %s),\n", f.Name, typ, f.Tag, required, g.getDefault(f, s.Name))
				}
				fmt.Fprintf(&b, "%s._fields = (\n%s)\n\n", s.Name, rows.String())
			}
			for _, i := range n.Interfaces {
				g.emitInterface(&b, i)
			}
		}
		if err := ctx.WriteFile(filepath.Join(dir, req.BaseName+".py"), []byte(b.String())); err != nil {
			return err
		}
		initFile := filepath.Join(dir, "__init__.py")
		if req.OutputTarget != "" && !strings.HasSuffix(strings.ToLower(req.OutputTarget), ".zip") && !strings.HasSuffix(strings.ToLower(req.OutputTarget), ".jar") {
			if _, err := os.Lstat(filepath.Join(req.OutputTarget, initFile)); err == nil {
				continue
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		if err := ctx.WriteFile(initFile, nil); err != nil {
			return err
		}
	}
	return nil
}

func (g *Generator) emitInterface(b *strings.Builder, i *ast.Interface) {
	table := "_" + i.Name + "_methods"
	fmt.Fprintf(b, "%s = {\n", table)
	var cb, proxy, server strings.Builder
	for _, op := range i.Operations {
		var params, results, inputs, outputs, all []string
		if op.ReturnType != nil && op.ReturnType.TypeName() != "void" {
			results = append(results, fmt.Sprintf("('', %s, 0)", g.makeDataType(op.ReturnType)))
			outputs = append(outputs, "_ret")
		}
		for j, p := range op.Params {
			all = append(all, p.Name)
			typ := g.makeDataType(p.Type)
			out := "False"
			if p.IsOut {
				out = "True"
				results = append(results, fmt.Sprintf("(%q, %s, %d)", p.Name, typ, j+1))
				outputs = append(outputs, p.Name)
			} else {
				inputs = append(inputs, p.Name)
			}
			params = append(params, fmt.Sprintf("(%q, %s, %d, %s)", p.Name, typ, j+1, out))
		}
		name := op.Name
		fmt.Fprintf(b, "    %q: ([%s], [%s]),\n", name, strings.Join(params, ", "), strings.Join(results, ", "))
		sig := table + "[" + fmt.Sprintf("%q", name) + "]"
		fmt.Fprintf(&cb, "    def callback_%s(%s):\n        raise NotImplementedError\n\n    def callback_%s_exception(self, ret):\n        raise NotImplementedError\n\n", name, strings.Join(append([]string{"self"}, outputs...), ", "), name)
		for _, async := range []bool{false, true} {
			args := []string{"self"}
			method := name
			extra := ""
			if async {
				args = append(args, "callback")
				method = "async_" + name
				extra = ", True, callback"
			}
			args = append(args, inputs...)
			args = append(args, "context=None")
			fmt.Fprintf(&proxy, "    def %s(%s):\n        return _invoke(self.prx, %q, %s, [%s], context%s)\n\n", method, strings.Join(args, ", "), name, sig, strings.Join(inputs, ", "), extra)
		}
		fmt.Fprintf(&server, "    def %s(%s):\n        raise NotImplementedError\n\n", name, strings.Join(append(append([]string{"self"}, all...), "current"), ", "))
		for _, push := range []bool{false, true} {
			method, send := "async_response_"+name, "sendResponse(tarsconst.TARSSERVERSUCCESS, data)"
			if push {
				method = "async_response_push" + name
				send = fmt.Sprintf("sendPushResponse(tarsconst.TARSSERVERSUCCESS, %q, data)", name)
			}
			fmt.Fprintf(&server, "    @staticmethod\n    def %s(%s):\n        data = _encode(current.getRequestVersion(), %s[1], [%s])\n        current.%s\n\n", method, strings.Join(append([]string{"current"}, outputs...), ", "), sig, strings.Join(outputs, ", "), send)
		}
	}
	fmt.Fprintf(b, `}


class %[1]sPrxCallback(ServantProxyCallback):
    def onDispatch(self, reqmsg):
        name = reqmsg.response.status.get("TARS_FUNC") or reqmsg.request.sFuncName
        if name not in %[2]s:
            return tarsconst.TARSSERVERNOFUNCERR
        response = reqmsg.response
        if response.iRet != tarsconst.TARSSERVERSUCCESS:
            getattr(self, 'callback_' + name + '_exception')(response.iRet)
        else:
            getattr(self, 'callback_' + name)(*_decode(%[2]s[name][1], response))
        return tarsconst.TARSSERVERSUCCESS

%[3]s
class %[1]sProxy:
    def __init__(self, servant_obj):
        self.prx = Helper.get_servant_prx(servant_obj)

    def tars_set_push_callback(self, callback, message_type=None):
        class Push(ServantProxyCallback):
            def onDispatch(self, msg):
                response = msg.response
                if response.iRet != 0 or response.sResultDesc == "_reconnect_":
                    return response.iRet
                data = response.buffer()
                if message_type is not None:
                    data = message_type.readFrom(tarscore.TarsInputStream(data))
                callback(data)
                return tarsconst.TARSSERVERSUCCESS

        # Retain the Python override for the lifetime of the C++ subscription.
        handler = Push() if callback is not None else None
        self.prx.tars_set_push_callback(handler)
        self._push_handler = handler


%[4]s
class %[1]s(Servant):
    def onDispatch(self, current, response):
        return _dispatch(self, %[2]s, current, response)

%[5]s
`, i.Name, table, cb.String(), proxy.String(), server.String())
}
