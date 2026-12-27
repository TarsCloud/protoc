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
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

// Generator generates Python code
type Generator struct {
	baseDir     string
	flat        bool
	legacy      bool
	packageName string
	prefix      string
	imported    map[string]string
}

// NewGenerator creates a new Python generator
func NewGenerator(baseDir string) *Generator {
	return &Generator{baseDir: baseDir}
}

// Hard keywords cannot appear in a dotted import, even after a dot.
var packageComponent = regexp.MustCompile(`^[a-zA-Z_]\w*$`)
var keyword = regexp.MustCompile(`^(False|None|True|and|as|assert|async|await|break|class|continue|def|del|elif|else|except|finally|for|from|global|if|import|in|is|lambda|nonlocal|not|or|pass|raise|return|try|while|with|yield)$`)

func validateImports(req *compiler.GenerateRequest) error {
	if keyword.MatchString(req.BaseName) {
		return i18n.Errorf("Python keyword %q cannot be an IDL basename", "Python 关键字 %q 不能作为 IDL 文件名", req.BaseName)
	}
	if req.File != nil {
		for _, file := range append([]*compiler.FileDescriptor{req.File}, req.File.TransitiveDeps...) {
			base := strings.TrimSuffix(filepath.Base(file.Name), filepath.Ext(file.Name))
			if keyword.MatchString(base) {
				return i18n.Errorf("Python keyword %q cannot be an IDL basename", "Python 关键字 %q 不能作为 IDL 文件名", base)
			}
			if req.Option("layout", "") != "flat" || req.Options["base-package"] != "" || req.Options["runtime"] == "legacy" {
				for _, ns := range file.Document.Namespaces {
					if keyword.MatchString(ns.Name) {
						return i18n.Errorf("Python keyword %q cannot be a package name", "Python 关键字 %q 不能作为包名", ns.Name)
					}
				}
			}
		}
	}
	for _, part := range strings.Split(req.Option("import_prefix", ""), ".") {
		if keyword.MatchString(part) {
			return i18n.Errorf("Python keyword %q in import prefix", "导入前缀中包含 Python 关键字 %q", part)
		}
	}
	return nil
}

// NewCodeGenerator returns a compiler.CodeGenerator for Python.
func NewCodeGenerator() compiler.CodeGenerator {
	return &compiler.FuncGenerator{
		LangName:        "python",
		LangAliases:     []string{"py"},
		LangDescription: "Python 代码",
		LangFileExt:     ".py",
		GenerateFunc: func(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) error {
			if err := req.ValidateFileIdentifiers("Python"); err != nil {
				return err
			}
			if req.Option("layout", "") == "flat" && req.Options["base-package"] == "" && req.Options["runtime"] != "legacy" {
				if err := req.ValidateFlatNames(); err != nil {
					return err
				}
			}
			if err := req.CheckFieldNames("Python", nil, "writeTo", "readFrom", "toBuffer", "fromBuffer", "writeToJson", "readFromJson", "toJsonString", "fromJsonString", "writeToJsonString", "readFromJsonString", "_fields", "__tars_class__", "__init__", "__dict__"); err != nil {
				return err
			}
			if err := validateImports(req); err != nil {
				return err
			}
			g := NewGenerator("")
			g.legacy = req.Options["runtime"] == "legacy"
			g.packageName = strings.TrimSuffix(req.Option("base-package", ""), ".")
			if g.legacy && g.packageName == "" {
				g.packageName = "com.qq"
			}
			if req.Options["base-package"] != "" {
				for _, part := range strings.Split(g.packageName, ".") {
					if !packageComponent.MatchString(part) || keyword.MatchString(part) {
						return i18n.Errorf("invalid Python package %q", "无效的 Python 包名 %q", g.packageName)
					}
				}
			}
			g.flat = req.Option("layout", "") == "flat" && g.packageName == ""
			if prefix := req.Option("import_prefix", ""); prefix != "" {
				if !regexp.MustCompile(`^[a-zA-Z_]\w*(\.[a-zA-Z_]\w*)*$`).MatchString(prefix) {
					return i18n.Errorf("invalid Python import prefix %q", "无效的 Python 导入前缀 %q", prefix)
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
	return fmt.Sprintf("%s = %s\n", c.Name, g.getDefault(&ast.Field{Type: c.Type, HasDefault: true, DefaultValue: c.Value}, ""))
}

func (g *Generator) typeName(t *ast.CustomType) string {
	return g.imported[t.ResolvedSID] + t.TypeName_
}

// Bind coders and default factories to the defining module, even when
// another dependency or the current module exports the same short name.
func (g *Generator) imports(b *strings.Builder, req *compiler.GenerateRequest, dir string) {
	g.imported = make(map[string]string)
	aliases := make(map[string]string)
	add := func(ns *ast.Namespace, base string) {
		path := ns.Name + "." + base
		if g.packageName != "" {
			path = g.packageName + "." + path
		}
		if g.flat {
			path = "." + base
		}
		alias, ok := aliases[path]
		if !ok {
			alias = fmt.Sprintf("_tars_dep%d", len(aliases))
			aliases[path] = alias
			if g.flat {
				fmt.Fprintf(b, "from . import %s as %s\n", base, alias)
			} else {
				fmt.Fprintf(b, "import %s as %s\n", path, alias)
			}
		}
		for _, s := range ns.Structs {
			g.imported[ns.Name+"::"+s.Name] = alias + "."
		}
		for _, e := range ns.Enums {
			g.imported[ns.Name+"::"+e.Name] = alias + "."
		}
	}
	if req.File != nil {
		for _, dep := range req.File.TransitiveDeps {
			base := strings.TrimSuffix(filepath.Base(dep.Name), filepath.Ext(dep.Name))
			for _, ns := range dep.Document.Namespaces {
				add(ns, base)
			}
		}
	} else {
		for _, inc := range req.Document.Includes {
			fmt.Fprintf(b, "from .%s import *\n", strings.TrimSuffix(filepath.Base(inc), filepath.Ext(inc)))
		}
	}
	if !g.flat {
		for _, ns := range req.Document.Namespaces {
			if ns.Name != dir {
				add(ns, req.BaseName)
			}
		}
	}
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
		return g.typeName(v)
	}
	return "tarscore.int32"
}

func (g *Generator) getDefault(f *ast.Field, structName string) string {
	if f.HasDefault && f.DefaultValue != "" {
		if v, ok := f.Type.(*ast.CustomType); ok && v.ResolvedKind == ast.ResolvedEnum {
			value := f.DefaultValue
			if !strings.ContainsAny(value[:1], "0123456789-") {
				parts := strings.Split(value, "::")
				return g.typeName(v) + "." + parts[len(parts)-1]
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
		return g.typeName(v) + "()"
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

//go:embed legacy.py.tmpl
var legacyRPC string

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
	doc, err := req.ResolvedDocument(true)
	if err != nil {
		return err
	}
	owners := make(map[string]string)
	for _, ns := range doc.Namespaces {
		dir := ns.Name
		if g.flat {
			dir = ""
			var names []string
			for _, e := range ns.Enums {
				names = append(names, e.Name)
			}
			for _, s := range ns.Structs {
				names = append(names, s.Name)
			}
			for _, c := range ns.Consts {
				names = append(names, c.Name)
			}
			for _, i := range ns.Interfaces {
				names = append(names, i.Name, i.Name+"Proxy", i.Name+"PrxCallback")
			}
			for _, name := range names {
				if owner, ok := owners[name]; ok {
					return i18n.Errorf("Python flat layout: %s and %s both export %s in %s.py; use the native layout", "Python 扁平布局中 %s 和 %s 都导出 %s（%s.py），请使用原生布局", owner, ns.Name, name, req.BaseName)
				}
				owners[name] = ns.Name
			}
		}
		groups[dir] = append(groups[dir], ns)
	}
	for dir, namespaces := range groups {
		var b strings.Builder
		if g.legacy {
			b.WriteString("# -*- coding: utf-8 -*-\n")
		}
		b.WriteString("# Generated by tarsc. Do not edit.\nimport json\n")
		if g.legacy {
			fmt.Fprintf(&b, "from %stars.core import tarscore\n", g.prefix)
		} else {
			fmt.Fprintf(&b, "from %stars.core import tarscore, tarsconst\n", g.prefix)
		}
		rpc := false
		for _, n := range namespaces {
			rpc = rpc || len(n.Interfaces) > 0
		}
		if rpc && g.legacy {
			fmt.Fprintf(&b, "from %stars.__rpc import ServantProxy\n", g.prefix)
		} else if rpc {
			fmt.Fprintf(&b, "from %stars.kernel import Helper, Servant, ServantProxy, ServantProxyCallback\n", g.prefix)
		}
		if g.legacy {
			// The Python 2 SDK uses old-style classes without object.__init__.
			b.WriteString("\n" + strings.Replace(structCode, "        super().__init__()\n", "", 1))
			b.WriteString("\n_Struct._write_defaults = True\n")
		} else {
			b.WriteString("\n" + structCode)
		}
		if rpc && g.legacy {
			b.WriteString(legacyRPC + "\n")
		} else if rpc {
			b.WriteString(rpcCode)
		}
		for _, n := range namespaces {
			for _, e := range n.Enums {
				b.WriteString(g.generateEnum(e) + "\n")
			}
			for _, s := range n.Structs {
				fmt.Fprintf(&b, "\nclass %s(_Struct):\n    __tars_class__ = %q\n", s.Name, n.Name+"."+s.Name)
			}
		}
		g.imports(&b, req, dir)
		// Bind fields after all classes exist, including forward references.
		for _, n := range namespaces {
			for _, c := range n.Consts {
				b.WriteString(g.generateConst(c))
			}
			for _, s := range n.Structs {
				fields := s.WireFields()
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
		if g.packageName != "" {
			dir = filepath.Join(strings.ReplaceAll(g.packageName, ".", "/"), dir)
		}
		if err := req.WriteSource(ctx, filepath.Join(dir, req.BaseName+".py"), []byte(b.String())); err != nil {
			return err
		}
		for folder := dir; folder != "."; folder = filepath.Dir(folder) {
			initFile := filepath.Join(folder, "__init__.py")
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
		if g.legacy {
			args := append([]string{"self"}, inputs...)
			args = append(args, "context=None")
			fmt.Fprintf(&proxy, "    def %s(%s):\n        return _legacy_invoke(self, %q, %s, [%s], context)\n\n", name, strings.Join(args, ", "), name, sig, strings.Join(inputs, ", "))
			continue
		}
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
	if g.legacy {
		fmt.Fprintf(b, "}\n\nclass %sProxy(ServantProxy):\n    pass\n%s\n", i.Name, proxy.String())
		return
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
