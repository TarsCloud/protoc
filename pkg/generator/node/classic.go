package node

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

//go:embed classic.ts.tmpl
var runtimeTS string

//go:embed object.ts.tmpl
var objectTS string

//go:embed helpers.ts.tmpl
var helpersTS string

//go:embed rpc.ts.tmpl
var rpcTS string

//go:embed long.ts.tmpl
var exactLongTS string

//go:embed raw.ts.tmpl
var rawStringTS string

type wire struct{ kind, proto, initial, ts, id string }

type modelOptions struct {
	longType string
	binary   bool
}

func describe(t ast.Type, ns string) wire { return modelOptions{longType: "number"}.describe(t, ns) }
func (o modelOptions) describe(t ast.Type, ns string) wire {
	switch v := t.(type) {
	case *ast.BuiltinType:
		if v.Kind == ast.KindVoid {
			return wire{ts: "void"}
		}
		k := []string{"", "Boolean", "Int8", "Int16", "Int32", "Int64", "Float", "Double", "String"}[v.Kind]
		if v.IsUnsigned {
			k = fmt.Sprintf("UInt%d", v.UnsignedBits())
		}
		d, ts := "0", "number"
		if k == "String" {
			d, ts = `""`, "string"
		} else if k == "Boolean" {
			d, ts = "false", "boolean"
		}
		id := []string{"", "bool", "char", "short", "int32", "int64", "float", "double", "string"}[v.Kind]
		if k == "Int64" && o.longType != "number" {
			return wire{k, "exactLong", longLiteral("0", o.longType), o.longType, id}
		}
		if k == "String" && o.binary {
			return wire{k, "rawString", `Buffer.alloc(0)`, "Buffer", id}
		}
		return wire{k, "S." + k, d, ts, id}
	case *ast.CustomType:
		if v.Namespace != "" {
			ns = v.Namespace
		}
		name := ns + "." + v.TypeName_
		if v.ResolvedKind == ast.ResolvedEnum {
			initial := "0"
			if v.ResolvedEnum != nil && len(v.ResolvedEnum.Members) > 0 && v.ResolvedEnum.Members[0].Value != 0 {
				initial = name + "." + v.ResolvedEnum.Members[0].Name
			}
			return wire{"Int32", "S.Int32", initial, name, "int32"}
		}
		return wire{"Struct", name, name, name, name}
	case *ast.VectorType:
		x := o.describe(v.ElementType, ns)
		if x.kind == "Int8" {
			return wire{"Bytes", "S.BinBuffer", "S.BinBuffer", "Stream.BinBuffer", "list(char)"}
		}
		p := "S.List(" + x.proto + ")"
		return wire{"List", p, p, "Stream.List<" + x.ts + ">", "list(" + x.id + ")"}
	case *ast.MapType:
		a, b := o.describe(v.KeyType, ns), o.describe(v.ValueType, ns)
		// Tars maps store string keys as property names even in binary mode.
		if a.kind == "String" {
			a = describe(v.KeyType, ns)
		}
		p := "S.Map(" + a.proto + "," + b.proto + ")"
		tsMap := "Stream.Map"
		if a.ts == "bigint" {
			tsMap = "Stream.HeroMap"
		}
		return wire{"Map", p, p, tsMap + "<" + a.ts + "," + b.ts + ">", "map(" + a.id + ", " + b.id + ")"}
	}
	return wire{ts: "void"}
}

// IDL permits base-prefixed integers; the stream string API accepts decimal.
func decimalLong(value string) string {
	if i, err := strconv.ParseInt(value, 0, 64); err == nil {
		return strconv.FormatInt(i, 10)
	}
	return value
}

func longLiteral(value, mode string) string {
	if mode == "bigint" {
		return "BigInt(" + strconv.Quote(decimalLong(value)) + ")"
	}
	return strconv.Quote(decimalLong(value))
}

func field(w wire, name string, tag int, required, out bool, def string) string {
	if def != "" {
		if w.kind == "Int64" && w.ts != "number" {
			def = longLiteral(def, w.ts)
		} else if w.kind == "String" {
			def = QuoteJSString(UnwrapQuotedString(def))
			if w.ts == "Buffer" {
				def = "Buffer.from(" + def + ")"
			}
		}
		if w.kind == "Int32" && w.ts != "number" && !strings.ContainsAny(def[:1], "-0123456789") {
			parts := strings.Split(def, "::")
			def = w.ts + "." + parts[len(parts)-1]
		}
		w.initial = def
	}
	// The 20200627 tars2node uses true for an uninitialized bool. Receivers using
	// the IDL zero value must still get that true on the wire.
	extra := ""
	if w.ts == "Buffer" {
		extra = "raw:true,"
	}
	// Send non-zero implicit enum defaults explicitly to zero-default peers.
	if !required && def == "" && (w.kind == "Boolean" && w.initial == "true" || w.kind == "Int32" && w.ts != "number" && w.initial != "0") {
		extra = "writeAlways:true,"
	}
	return fmt.Sprintf("{name:%q,tag:%d,required:%t,out:%t,kind:%q,id:%q,%stype:()=>%s}", name, tag, required, out, w.kind, w.id, extra, w.initial)
}

func classic(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) error {
	if err := req.ValidateFlatNames(); err != nil {
		return err
	}
	minimal := req.BoolOption("r-minimal", false) || req.Options["r-reserved"] != ""
	if minimal && req.File != nil {
		file, err := minimalFile(req)
		if err != nil {
			return err
		}
		view := *req
		view.File = file
		req = &view
	}
	if (minimal || req.BoolOption("r", false)) && req.File != nil {
		// Dependencies always export models, even when the root is a proxy or servant.
		depReq := *req
		depReq.Options = make(map[string]string)
		for key, val := range req.Options {
			if key != "client" && key != "server" && key != "r" && key != "optimize" {
				depReq.Options[key] = val
			}
		}
		for _, dep := range req.File.TransitiveDeps {
			// Explicit model inputs own their output, including --optimize=s.
			if dep.IsPrimary && len(req.PrimaryFiles) > 0 && !req.BoolOption("client", false) && !req.BoolOption("server", false) {
				continue
			}
			depReq.File, depReq.Document, depReq.FileName = dep, dep.Document, dep.Name
			depReq.BaseName = strings.TrimSuffix(filepath.Base(dep.Name), filepath.Ext(dep.Name))
			if err := renderClassic(&depReq, ctx); err != nil {
				return err
			}
		}
	}
	return renderClassic(req, ctx)
}

func renderClassic(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) error {
	web := req.BoolOption("web", false)
	small := req.Options["optimize"] == "s"
	reserved := []string{"constructor", "__proto__"}
	if !web {
		reserved = append(reserved, "_classname", "_writeTo", "_equal", "_genKey", "toObject", "readFromObject", "toBinBuffer")
	} else if !req.BoolOption("ts", false) {
		reserved = append(reserved, "toObject")
	}
	if err := req.CheckFieldNames("Node.js/TypeScript", nil, reserved...); err != nil {
		return err
	}
	longType := req.Option("long_type", "number")
	if longType != "number" && longType != "string" && longType != "bigint" {
		return i18n.Errorf("invalid long_type", "无效的 long_type")
	}
	o := modelOptions{longType, req.BoolOption("string-binary-encoding", false)}
	client, server := req.BoolOption("client", false), req.BoolOption("server", false)
	ts, dts := req.BoolOption("ts", false), req.BoolOption("dts", false)
	if client && server || ts && dts || web && (client || server) {
		return i18n.Errorf("conflicting tars2node output modes", "tars2node 输出模式冲突")
	}
	var resolved []*ast.Namespace
	for _, ns := range req.Document.Namespaces {
		if web && len(ns.Structs)+len(ns.Enums)+len(ns.Consts) == 0 {
			continue
		}
		view, err := req.ResolvedNamespace(ns)
		if err != nil {
			return err
		}
		resolved = append(resolved, view)
	}
	if web && len(resolved) == 0 {
		return nil
	}
	name := req.BaseName
	if client {
		name += "Proxy"
	} else if !server {
		name += "Tars"
	}
	ext := ".js"
	if ts {
		ext = ".ts"
	}
	rpc := strconv.Quote(req.Option("rpc-path", "@tars/rpc"))
	stream := strconv.Quote(req.Option("stream-path", "@tars/stream"))
	render := func(decl bool) string {
		var b strings.Builder
		f := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
		typed := ts || decl
		if web {
			f("// Generated by tarsc for browsers.\n")
		} else {
			f("// Generated by tarsc.\n")
			if typed {
				f("import * as Stream from %s;\n", stream)
				if server || client {
					f("import * as Rpc from %s;\n", rpc)
				}
			}
			if typed && client {
				f(`export interface SharedFunctionInfo<Ret = any, Arg = any> extends Rpc.SharedFunctionInfo {
    tarsEncoder(...args: any[]): Stream.BinBuffer;
    tupEncoder(...args: any[]): Stream.UniAttribute;
    tarsDecoder(data: Rpc.RpcResponse): Rpc.ProxyResponse<Ret, Arg>;
    tupDecoder(data: Rpc.RpcResponse): Rpc.ProxyResponse<Ret, Arg>;
    errorResponser(data: Rpc.RpcResponse): never;
}
`)
			}
			if !decl {
				f("'use strict';\n")
				helpers := helpersTS
				if small {
					helpers = ""
				}
				code := strings.Replace(runtimeTS, "HELPERS", helpers, 1)
				if !small || client || server {
					code += objectTS
				}
				if client || server {
					code += rpcTS
				}
				if o.binary {
					code += rawStringTS
				}
				if longType != "number" {
					code += strings.ReplaceAll(exactLongTS, "LONG_CAST", map[string]string{"bigint": "BigInt", "string": "String"}[longType])
				}
				if !ts {
					code = strings.NewReplacer(": any", "", " as any", "").Replace(code)
				}
				f("%s\n", strings.NewReplacer(`"@tars/stream"`, stream, `"@tars/rpc"`, rpc).Replace(code))
			}
		}
		// Import each dependency from its own Tars file. Several files may
		// extend the same module, e.g. QueryF and EndpointF both use tars.
		seen := map[string]bool{}
		for _, ns := range resolved {
			if !typed && !seen[ns.Name] {
				f("const %s = exports.%s = {};\n", ns.Name, ns.Name)
				seen[ns.Name] = true
			}
		}
		if req.File != nil {
			var used map[string]bool
			if web {
				used = webReferences(resolved)
			}
			for idx, dep := range req.File.TransitiveDeps {
				if web && !usesWebModels(used, dep.Document) {
					continue
				}
				stem := filepath.Base(dep.Name)
				source := "./" + strings.TrimSuffix(stem, filepath.Ext(stem)) + "Tars"
				if typed {
					f("import * as dep%d from %q;\n", idx, source)
				}
				for _, ns := range dep.Document.Namespaces {
					n := ns.Name
					if web && len(ns.Structs)+len(ns.Enums)+len(ns.Consts) == 0 {
						continue
					}
					if !typed {
						if !seen[n] {
							f("const %s = exports.%s = {};\n", n, n)
							seen[n] = true
						}
						f("Object.assign(%s,require(%q).%s);\n", n, source, n)
						continue
					}
					f("export namespace %s {\n", n)
					alias := func(id string) { f("export import %s = dep%d.%s.%s;\n", id, idx, n, id) }
					for _, x := range ns.Structs {
						alias(x.Name)
					}
					for _, x := range ns.Enums {
						alias(x.Name)
					}
					for _, x := range ns.Consts {
						alias(x.Name)
					}
					f("}\n")
				}
			}
		}
		for _, ns := range ast.EnumsFirst(resolved) {
			n := ns.Name
			if typed {
				f("export namespace %s {\n", n)
			}
			emit := func(id, typ, expr string) {
				if typed {
					f("export const %s: %s", id, typ)
				} else {
					f("%s.%s", n, id)
				}
				if !decl {
					f(" = %s", expr)
				}
				f(";\n")
			}
			for _, e := range ns.Enums {
				if typed {
					if decl && !req.BoolOption("enum-reverse-mappings", false) {
						f("export const enum %s {", e.Name)
					} else {
						f("export enum %s {", e.Name)
					}
				} else {
					f("%s.%s = {", n, e.Name)
				}
				sep := ":"
				if typed {
					sep = "="
				}
				for _, m := range e.Members {
					f("%s%s%d,", m.Name, sep, m.Value)
				}
				f("}\n")
				if !typed && req.BoolOption("enum-reverse-mappings", false) {
					for _, m := range e.Members {
						f("%s.%s[%d] = %q;\n", n, e.Name, m.Value, m.Name)
					}
				}
				if ts && !web {
					f("export namespace %s { export const _classname = %q; export const _write = S.Int32._write; export const _read = S.Int32._read; }\n", e.Name, n+"."+e.Name)
				} else if !decl && !web {
					f("Object.assign(%s.%s,{_classname:%q,_write:S.Int32._write,_read:S.Int32._read});\n", n, e.Name, n+"."+e.Name)
				}
			}
			for _, c := range ns.Consts {
				value := c.Value
				if c.Type.TypeName() == "string" {
					value = QuoteJSString(UnwrapQuotedString(value))
				}
				w := o.describe(c.Type, n)
				if w.ts == "Buffer" {
					value = "Buffer.from(" + value + ")"
				}
				if ct, ok := c.Type.(*ast.CustomType); ok && ct.ResolvedEnum != nil {
					value = w.ts + "." + value
				}
				if w.kind == "Int64" && longType != "number" {
					value = longLiteral(value, longType)
				}
				emit(c.Name, w.ts, value)
			}
			for _, s := range ns.Structs {
				if web {
					writeWebStruct(&b, n, s, longType, ts, decl, small)
					continue
				}
				var fields, keys []string
				if typed && small {
					f("export interface %s {\n", s.Name)
				} else if typed {
					f("export namespace %s { export type Object = Record<string,any>; }\n", s.Name)
					f("export interface %s {toObject(): %s.Object; readFromObject(obj: object): this; toBinBuffer(): Stream.BinBuffer;\n", s.Name, s.Name)
				}
				for _, x := range s.Fields {
					w := o.describe(x.Type, n)
					if w.kind == "Boolean" && !x.HasDefault && req.BoolOption("bool_default", x.IsRequired || req.Options["compat"] == "tars2node") {
						w.initial = "true"
					}
					fields = append(fields, field(w, x.Name, x.Tag, x.IsRequired, false, x.DefaultValue))
					if typed {
						f("%s: %s;\n", x.Name, w.ts)
					}
				}
				for _, k := range ns.KeyDecls {
					if k.StructName == s.Name {
						for _, a := range k.Fields {
							keys = append(keys, strconv.Quote(a))
						}
					}
				}
				if typed {
					f("}\n")
				}
				signature := fmt.Sprintf("{new(): %s; new: () => %s; create(input: any): %s}", s.Name, s.Name, s.Name)
				if small {
					signature = fmt.Sprintf("{new(): %s; _readFrom(input: any): %s}", s.Name, s.Name)
				}
				emit(s.Name, signature, fmt.Sprintf("structure(%q,[%s],[%s])", n+"."+s.Name, strings.Join(fields, ","), strings.Join(keys, ",")))
			}
			if server || client {
				for _, iface := range ns.Interfaces {
					id, helper := iface.Name+"Proxy", "proxy"
					if server {
						id, helper = iface.Name+"Imp", "servant"
					}
					if typed {
						f("export interface %s {\n", id)
						if client {
							f("setTimeout(ms:number):void; getTimeout():number; setVersion(v:number):void; getVersion():number;\n")
							f("setPushCallback(callback: ((data: Buffer, packet: unknown) => void) | null): void;\n")
							f("setTypedPushCallback<T>(type: {create(input:any):T} | {_readFrom(input:any):T}, callback: (value:T) => void):void;\n")
						} else {
							f("initialize():void; onDispatch(current:any, name:string, buffer:Stream.BinBuffer):number;\n")
						}
					}
					var ops, currents, statics []string
					ping := &ast.Operation{Name: "tars_ping", ReturnType: &ast.BuiltinType{Kind: ast.KindInt}}
					for _, op := range append([]*ast.Operation{ping}, iface.Operations...) {
						w := o.describe(op.ReturnType, n)
						ret := "null"
						if w.ts != "void" {
							ret = field(w, "", 0, true, false, "")
						}
						var params, in, out []string
						for i, p := range op.Params {
							t := o.describe(p.Type, n)
							params = append(params, field(t, p.Name, i+1, true, p.IsOut, ""))
							arg := p.Name + ": " + t.ts
							if p.IsOut {
								out = append(out, arg)
							}
							if !p.IsOut || server {
								in = append(in, arg)
							}
						}
						ops = append(ops, fmt.Sprintf("{name:%q,ret:%s,params:[%s]}", op.Name, ret, strings.Join(params, ",")))
						if typed {
							if client {
								statics = append(statics, fmt.Sprintf("%s: SharedFunctionInfo<%s,{%s}>", op.Name, w.ts, strings.Join(out, ",")))
								in = append(in, "options?: object")
								f("%s(%s):Promise<{request:any,response:{costtime:number,return:%s,arguments:{%s}}}>;\n", op.Name, strings.Join(in, ","), w.ts, strings.Join(out, ","))
							} else if op != ping {
								result := out
								if w.ts != "void" {
									result = append([]string{"ret: " + w.ts}, out...)
								}
								currents = append(currents, fmt.Sprintf("export interface %sCurrent extends Rpc.TarsCurrent { sendResponse(%s):void; }", op.Name, strings.Join(result, ",")))
								f("%s(%s):void;\n", op.Name, strings.Join(append([]string{"current: " + id + "." + op.Name + "Current"}, in...), ","))
							}
						}
					}
					if typed {
						f("}\n")
					}
					if len(currents) > 0 {
						f("export namespace %s {\n%s\n}\n", id, strings.Join(currents, "\n"))
					}
					emit(id, "{new(): "+id+"; prototype: "+id+"; "+strings.Join(statics, "; ")+"}", helper+"(["+strings.Join(ops, ",\n")+"])")
				}
			}
			if typed {
				f("}\n")
			}
		}
		return b.String()
	}
	if err := req.WriteSource(ctx, name+ext, []byte(render(false))); err != nil {
		return err
	}
	if dts {
		if err := req.WriteSource(ctx, name+".d.ts", []byte(render(true))); err != nil {
			return err
		}
	}
	if server {
		path := name + "Imp" + ext
		if _, err := os.Lstat(filepath.Join(req.OutputTarget, path)); os.IsNotExist(err) {
			code := fmt.Sprintf("module.exports = require(%q);\n", "./"+name)
			if ts {
				code = fmt.Sprintf("export * from %q;\n", "./"+name)
			}
			var stub strings.Builder
			if ts {
				fmt.Fprintf(&stub, "import * as api from %q;\n", "./"+name)
			} else {
				fmt.Fprintf(&stub, "const api = require(%q);\n", "./"+name)
			}
			for _, ns := range req.Document.Namespaces {
				for _, iface := range ns.Interfaces {
					for _, op := range iface.Operations {
						args := []string{"current"}
						for _, p := range op.Params {
							args = append(args, p.Name)
						}
						fmt.Fprintf(&stub, "api.%s.%sImp.prototype.%s = function (%s) {\n    throw new Error(%q);\n};\n", ns.Name, iface.Name, op.Name, strings.Join(args, ", "), op.Name+" not implemented")
					}
				}
			}
			return ctx.WriteFile(path, []byte(stub.String()+code))
		} else if err != nil {
			return err
		}
	}
	return nil
}
