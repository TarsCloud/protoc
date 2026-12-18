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

// Package kotlin generates idiomatic Kotlin code from Tars IDL, interoperable with
// TarsJava 2.0 (zero-reflection static RPC) and TarsCpp/TarsGo/TarsRust at the wire level.
package kotlin

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/internal/jvm"
	"github.com/TarsCloud/protoc/pkg/ast"
)

const (
	// ModeAll generates Prx, PrxProxy, PrxCallback, Servant, and ServantDispatcher (default).
	ModeAll = "all"
	// ModeServant generates only server-side Servant and ServantDispatcher files.
	ModeServant = "servant"
	// ModeClient generates only client-side Prx, PrxProxy, and PrxCallback files.
	ModeClient = "client"
)

// Options holds configuration parameters for Kotlin code generation.
type Options struct {
	// PackagePrefix is prepended to the lowercased IDL module name (e.g. "com.qq.tars.demo.").
	PackagePrefix string
	// PackageOverride overrides the exact Kotlin package for primary document namespaces
	// without appending the lowercased IDL module name.
	PackageOverride string
	// Mode selects which RPC interface files to emit: "all", "client", or "servant".
	Mode string
	// Coroutines controls whether Kotlin coroutine suspend extension functions
	// (`suspend fun <Iface>Prx.<op>Async(...)`) are generated alongside Prx interfaces.
	Coroutines bool
}

// DefaultOptions returns the default Kotlin generator options.
func DefaultOptions() Options {
	return Options{
		Mode:       ModeAll,
		Coroutines: true,
	}
}

// Generator generates Kotlin source files compatible with TarsJava 2.0.0.
type Generator struct {
	constants jvm.Constants
	baseDir   string
	opts      Options

	// Per-document symbol tables rebuilt at the start of every GenerateFiles call.
	enumsByFull     map[string]bool            // "Ns::EnumName" -> true
	enumsByShort    map[string]bool            // "EnumName" -> true
	structsByFull   map[string]bool            // "Ns::StructName" -> true
	enumByMember    map[string]string          // "Member" or "Ns::Member" -> "Ns::EnumName"
	enumPkgByFull   map[string]string          // "Ns::EnumName" -> package
	structPkgByFull map[string]string          // "Ns::StructName" -> package
	enumNsByShort   map[string]string          // "EnumName" -> Ns (first seen, primary preferred)
	structNsByShort map[string]string          // "StructName" -> Ns (first seen, primary preferred)
	nsLocalSymbols  map[string]map[string]bool // lower(ns) -> local type simple names
	docNamespaces   map[string]bool            // lower(ns) declared in primary document
}

// NewGenerator creates a new Kotlin generator writing into baseDir.
func NewGenerator(baseDir string) *Generator {
	return &Generator{
		baseDir: baseDir,
		opts:    DefaultOptions(),
	}
}

// Options returns a copy of the generator's current options.
func (g *Generator) Options() Options {
	return g.opts
}

// SetPackagePrefix sets the Kotlin package prefix (e.g. "com.qq.tars.demo.").
func (g *Generator) SetPackagePrefix(prefix string) {
	g.opts.PackagePrefix = strings.TrimSpace(prefix)
}

// SetPackageName sets an exact Kotlin package override for primary document namespaces
// without appending the lowercased IDL module name (e.g. "com.qq.tars.support.admin").
func (g *Generator) SetPackageName(pkg string) {
	g.opts.PackageOverride = strings.TrimSpace(pkg)
}

// SetServantMode sets whether to generate Servant only (true) or client interfaces (false).
func (g *Generator) SetServantMode(isServant bool) {
	if isServant {
		g.opts.Mode = ModeServant
	} else {
		g.opts.Mode = ModeClient
	}
}

// SetMode sets the interface generation mode: "all", "servant", or "client".
func (g *Generator) SetMode(mode string) error {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", ModeAll:
		g.opts.Mode = ModeAll
	case ModeServant:
		g.opts.Mode = ModeServant
	case ModeClient:
		g.opts.Mode = ModeClient
	default:
		return i18n.Errorf("unsupported kotlin mode %q (expected: all, servant, client)", "不支持的 Kotlin 模式 %q（可选 all、servant、client）", mode)
	}
	return nil
}

// SetCoroutines enables or disables generation of Kotlin coroutine `suspend fun <op>Async`
// extension functions on generated `<Iface>Prx` interfaces.
func (g *Generator) SetCoroutines(enabled bool) {
	g.opts.Coroutines = enabled
}

// ApplyOptions applies key-value generator options (e.g. from `--kotlin_opt` or `--kotlin_out=opts:dir`).
// Supported keys: "package_prefix", "package", "mode", "coroutines".
func (g *Generator) ApplyOptions(opts map[string]string) error {
	if len(opts) == 0 {
		return nil
	}
	keys := make([]string, 0, len(opts))
	for k := range opts {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		v := strings.TrimSpace(opts[k])
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "package_prefix":
			g.SetPackagePrefix(v)
		case "package":
			g.SetPackageName(v)
		case "mode":
			if err := g.SetMode(v); err != nil {
				return err
			}
		case "coroutines":
			if v == "" {
				g.SetCoroutines(true)
			} else {
				b, err := strconv.ParseBool(v)
				if err != nil {
					return i18n.Errorf("invalid kotlin coroutines option %q: %w", "无效的 Kotlin 协程选项 %q: %w", v, err)
				}
				g.SetCoroutines(b)
			}
		default:
			return i18n.Errorf("unknown kotlin option %q", "未知的 Kotlin 选项 %q", k)
		}
	}
	return nil
}

// Generate generates Kotlin source files and writes them under g.baseDir.
func (g *Generator) Generate(doc *ast.Document, baseName string) error {
	files, err := g.GenerateFiles(doc, baseName)
	if err != nil {
		return err
	}

	paths := make([]string, 0, len(files))
	for relPath := range files {
		paths = append(paths, relPath)
	}
	sort.Strings(paths)

	for _, relPath := range paths {
		fullPath := filepath.Join(g.baseDir, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			return i18n.Errorf("create output directory for %s: %w", "为 %s 创建输出目录失败: %w", relPath, err)
		}
		if err := os.WriteFile(fullPath, files[relPath], 0644); err != nil {
			return i18n.Errorf("write generated file %s: %w", "写入生成文件 %s 失败: %w", relPath, err)
		}
	}
	return nil
}

// GenerateFiles renders all Kotlin source files into an in-memory map of
// forward-slash relative path (e.g. "com/example/demoapp/Payload.kt") -> UTF-8 bytes.
// This method has no filesystem side effects and integrates directly with GeneratorContext.
func (g *Generator) GenerateFiles(doc *ast.Document, baseName string) (map[string][]byte, error) {
	if doc == nil {
		return nil, i18n.Errorf("kotlin generator: nil AST document", "Kotlin 生成器的 AST 文档为空")
	}

	if err := jvm.Validate(doc, "kotlin", g.opts.Mode != ModeServant, g.opts.Mode != ModeServant && g.opts.Coroutines); err != nil {
		return nil, err
	}
	g.resetIndex(doc)

	out := make(map[string][]byte)
	for _, ns := range doc.MergedNamespaces() {
		if err := g.generateNamespaceFiles(ns, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (g *Generator) resetIndex(doc *ast.Document) {
	g.enumsByFull = make(map[string]bool)
	g.enumsByShort = make(map[string]bool)
	g.structsByFull = make(map[string]bool)
	g.enumByMember = make(map[string]string)
	g.enumPkgByFull = make(map[string]string)
	g.structPkgByFull = make(map[string]string)
	g.enumNsByShort = make(map[string]string)
	g.structNsByShort = make(map[string]string)
	g.nsLocalSymbols = make(map[string]map[string]bool)
	g.docNamespaces = make(map[string]bool, len(doc.Namespaces))

	for _, ns := range doc.Namespaces {
		g.docNamespaces[strings.ToLower(ns.Name)] = true
	}

	// Index included namespaces first so primary document symbols take precedence on short-name lookup.
	for _, ns := range doc.IncludedNamespaces {
		g.registerNamespace(ns, false)
	}
	for _, ns := range doc.Namespaces {
		g.registerNamespace(ns, true)
	}
}

func (g *Generator) registerNamespace(ns *ast.Namespace, isPrimary bool) {
	if ns == nil {
		return
	}
	pkg := g.getPackageNameByName(ns.Name)
	nsLower := strings.ToLower(ns.Name)
	local := g.nsLocalSymbols[nsLower]
	if local == nil {
		local = make(map[string]bool)
		g.nsLocalSymbols[nsLower] = local
	}

	if len(ns.Consts) > 0 {
		local[firstUpStr(ns.Name)+"Consts"] = true
	}

	for _, e := range ns.Enums {
		full := ns.Name + "::" + e.Name
		g.enumsByFull[full] = true
		g.enumsByShort[e.Name] = true
		g.enumPkgByFull[full] = pkg
		if isPrimary || g.enumNsByShort[e.Name] == "" {
			g.enumNsByShort[e.Name] = ns.Name
		}
		local[e.Name] = true
		for _, m := range e.Members {
			g.enumByMember[ns.Name+"::"+m.Name] = full
			if isPrimary || g.enumByMember[m.Name] == "" {
				g.enumByMember[m.Name] = full
			}
		}
	}

	for _, s := range ns.Structs {
		full := ns.Name + "::" + s.Name
		g.structsByFull[full] = true
		g.structPkgByFull[full] = pkg
		if isPrimary || g.structNsByShort[s.Name] == "" {
			g.structNsByShort[s.Name] = ns.Name
		}
		local[s.Name] = true
	}

	for _, iface := range ns.Interfaces {
		local[iface.Name+"Prx"] = true
		local[iface.Name+"PrxProxy"] = true
		local[iface.Name+"PrxCallback"] = true
		local[iface.Name+"Servant"] = true
		local[iface.Name+"ServantDispatcher"] = true
	}
}

func (g *Generator) generateNamespaceFiles(ns *ast.Namespace, out map[string][]byte) error {
	pkgDir := strings.ReplaceAll(g.getPackageName(ns), ".", "/")

	write := func(name string, content []byte, constantModule string) error {
		rel := pkgDir + "/" + name
		if _, ok := out[rel]; ok {
			return i18n.Errorf("conflicting outputs for %q: duplicate Kotlin type or generated helper", "输出文件 %q 冲突，Kotlin 类型或生成的辅助类重复", rel)
		}
		marker, err := g.constants.Marker(constantModule, rel)
		if err != nil {
			return err
		}
		out[rel] = append([]byte(marker), content...)
		return nil
	}
	if len(ns.Consts) > 0 {
		name, content := g.renderConstFile(ns)
		if err := write(name, content, ns.Name); err != nil {
			return err
		}
	}
	for _, e := range ns.Enums {
		name, content := g.renderEnumFile(ns, e)
		if err := write(name, content, ""); err != nil {
			return err
		}
	}
	for _, s := range ns.Structs {
		name, content := g.renderStructFile(ns, s)
		if err := write(name, content, ""); err != nil {
			return err
		}
	}
	type renderFunc func(*ast.Namespace, *ast.Interface) (string, []byte)
	var helpers []renderFunc
	if g.opts.Mode != ModeServant {
		helpers = append(helpers, g.renderPrxFile, g.renderPrxProxyFile, g.renderPrxCallbackFile)
	}
	if g.opts.Mode != ModeClient {
		helpers = append(helpers, g.renderServantFile, g.renderServantDispatcherFile)
	}
	for _, iface := range ns.Interfaces {
		for _, render := range helpers {
			name, content := render(ns, iface)
			if err := write(name, content, ""); err != nil {
				return err
			}
		}
	}
	return nil
}
