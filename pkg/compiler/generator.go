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

// Package compiler implements the core Google Protobuf (protoc)-style compiler
// architecture for tarsc: DescriptorPool & semantic validation, FileDescriptorSet
// serialization, CodeGenerator + GeneratorContext, Printer, external plugin IPC,
// and CommandLineInterface.
package compiler

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
)

const (
	// FeatureNone indicates no optional generator features.
	FeatureNone uint64 = 0
	// FeatureInsertionPoints indicates the generator emits or consumes @@tarsc_insertion_point markers.
	FeatureInsertionPoints uint64 = 1 << 0
	// FeatureDescriptorPool indicates the generator understands resolved DescriptorPool / FileDescriptor info.
	FeatureDescriptorPool uint64 = 1 << 1
)

// CodeGenerator mirrors google::protobuf::compiler::CodeGenerator.
// Built-in backends and adapters implement this interface so CommandLineInterface
// can drive every target uniformly with GeneratorContext, options, and zip/jar output.
type CodeGenerator interface {
	Name() string
	Aliases() []string
	Description() string
	FileExt() string
	SupportedFeatures() uint64
	Generate(req *GenerateRequest, ctx *GeneratorContext) error
}

// GenerateRequest carries the parsed and semantically linked inputs plus options
// for one code-generation invocation.
type GenerateRequest struct {
	// OutputTarget allows a generator to preserve existing package metadata.
	OutputTarget string
	Language     string
	PrimaryFiles []*FileDescriptor // explicit inputs for this generation batch
	// FileName is the canonical or virtual path of the input .tars file.
	FileName string
	// BaseName is the file stem without directory or extension.
	BaseName string
	// Document is the primary parsed (and semantically linked) AST document.
	Document *ast.Document
	// File is the linked FileDescriptor for Document (may be nil in standalone tests).
	File *FileDescriptor
	// Pool is the DescriptorPool containing this file and all transitive #include files.
	Pool *DescriptorPool
	// Parameter is the raw comma-separated option string from --<lang>_out=opts:dir,
	// --<lang>_opt=..., or -o lang:opts:dir.
	Parameter string
	// Options is the parsed key=value view of Parameter.
	Options map[string]string
}

// Option looks up key in r.Options, returning defaultVal if absent or empty.
func (r *GenerateRequest) Option(key, defaultVal string) string {
	if r == nil || r.Options == nil {
		return defaultVal
	}
	if v, ok := r.Options[key]; ok && v != "" {
		return v
	}
	return defaultVal
}

// BoolOption parses a boolean option from r.Options ("true"/"1"/"yes" vs "false"/"0"/"no").
func (r *GenerateRequest) BoolOption(key string, defaultVal bool) bool {
	if r == nil || r.Options == nil {
		return defaultVal
	}
	v, ok := r.Options[key]
	if !ok {
		return defaultVal
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return defaultVal
	}
}

// ParseGeneratorOptions parses a comma-separated protoc option string such as
// "package_prefix=com.example.,mode=servant,coroutines" into a map.
func ParseGeneratorOptions(param string) map[string]string {
	opts := make(map[string]string)
	if strings.TrimSpace(param) == "" {
		return opts
	}
	for _, part := range strings.Split(param, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if eq := strings.IndexByte(part, '='); eq >= 0 {
			k := strings.TrimSpace(part[:eq])
			v := strings.TrimSpace(part[eq+1:])
			if k != "" {
				opts[k] = v
			}
		} else {
			opts[part] = "true"
		}
	}
	return opts
}

// MergeGeneratorOptions joins two raw parameter strings and parses the merged map.
func MergeGeneratorOptions(baseParam, extraParam string) (string, map[string]string) {
	var parts []string
	if p := strings.TrimSpace(baseParam); p != "" {
		parts = append(parts, p)
	}
	if p := strings.TrimSpace(extraParam); p != "" {
		parts = append(parts, p)
	}
	merged := strings.Join(parts, ",")
	return merged, ParseGeneratorOptions(merged)
}

// WriteFileMap writes a map[relPath][]byte into ctx in deterministic sorted key order.
// Handy for backends exposing GenerateFiles(doc, baseName) (map[string][]byte, error).
func WriteFileMap(ctx *GeneratorContext, files map[string][]byte) error {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := ctx.WriteFile(k, files[k]); err != nil {
			return err
		}
	}
	return nil
}

// RunDirGeneratorIntoContext bridges a legacy directory-writing generator function
// into GeneratorContext by rendering into an isolated temp directory and ingesting
// every emitted file into ctx (preserving exact file counts, path-escape guards,
// atomic writes, and .zip/.jar archiving).
func RunDirGeneratorIntoContext(ctx *GeneratorContext, fn func(tmpDir string) error) error {
	tmpDir, err := os.MkdirTemp("", "tarsc-gen-*")
	if err != nil {
		return i18n.Errorf("create staging dir: %w", "创建暂存目录失败: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	if err := fn(tmpDir); err != nil {
		return err
	}

	var relPaths []string
	err = filepath.WalkDir(tmpDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return i18n.Errorf("invalid staged output %q", "无效的暂存输出 %q", p)
		}
		rel, err := filepath.Rel(tmpDir, p)
		if err != nil {
			return err
		}
		relPaths = append(relPaths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(relPaths)

	root, err := os.OpenRoot(tmpDir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, rel := range relPaths {
		data, err := root.ReadFile(filepath.FromSlash(rel))
		if err != nil {
			return err
		}
		if err := ctx.WriteFile(rel, data); err != nil {
			return err
		}
	}
	return nil
}

// FuncGenerator is a convenience struct implementing CodeGenerator via metadata + callback.
type FuncGenerator struct {
	LangName        string
	LangAliases     []string
	LangDescription string
	LangFileExt     string
	Features        uint64
	GenerateFunc    func(req *GenerateRequest, ctx *GeneratorContext) error
}

func (f *FuncGenerator) Name() string        { return f.LangName }
func (f *FuncGenerator) Aliases() []string   { return f.LangAliases }
func (f *FuncGenerator) Description() string { return f.LangDescription }
func (f *FuncGenerator) FileExt() string     { return f.LangFileExt }
func (f *FuncGenerator) SupportedFeatures() uint64 {
	return f.Features
}
func (f *FuncGenerator) Generate(req *GenerateRequest, ctx *GeneratorContext) error {
	if f.GenerateFunc == nil {
		return i18n.Errorf("generator %q has no GenerateFunc", "生成器 %q 缺少 GenerateFunc", f.LangName)
	}
	if req != nil && len(req.Options) > 0 {
		// Normalize booleans on a private copy, never on a shared request.
		local := *req
		local.Options = maps.Clone(req.Options)
		req = &local
		if err := validateBuiltinOptions(f.LangName, req.Options); err != nil {
			return err
		}
	}
	return f.GenerateFunc(req, ctx)
}

// ResolveLiteral follows visible IDL constants before a backend formats a
// default value. Enum members and literals are returned unchanged.
func (r *GenerateRequest) ResolveLiteral(namespace, value string) (string, error) {
	if r.Pool == nil {
		return value, nil
	}
	return r.Pool.resolveLiteral(r.File, namespace, value)
}

// ResolveDefault normalizes enum names and integer-to-floating conversions.
func (r *GenerateRequest) ResolveDefault(ns string, t ast.Type, raw string) (string, error) {
	value, err := r.ResolveLiteral(ns, raw)
	if err != nil {
		return "", err
	}
	if r.Pool != nil {
		if b, ok := t.(*ast.BuiltinType); ok && isIntegerKind(b.Kind) {
			if enumValue, found := r.Pool.lookupEnumMember(r.File, ns, value); found {
				value = enumValue
			}
		}
	}
	if b, ok := t.(*ast.BuiltinType); ok && (b.Kind == ast.KindFloat || b.Kind == ast.KindDouble) {
		return decimalFloatInput(value), nil
	}
	if ct, ok := t.(*ast.CustomType); ok && ct.ResolvedEnum != nil {
		name := enumDefaultName(ct.ResolvedEnum, value)
		if name == "" {
			return "", i18n.Errorf("invalid default %q for %s", "默认值 %q 对 %s 无效", value, ct.ResolvedSID)
		}
		return name, nil
	}
	return value, nil
}

// ResolvedNamespace gives generators a private view of literal values without
// rewriting the shared syntax tree used by subsequent output directives.
func (r *GenerateRequest) ResolvedNamespace(ns *ast.Namespace) (*ast.Namespace, error) {
	out := *ns
	out.Consts = nil
	for _, c := range ns.Consts {
		value, err := r.ResolveDefault(ns.Name, c.Type, c.Value)
		if err != nil {
			return nil, err
		}
		copy := *c
		copy.Value = value
		out.Consts = append(out.Consts, &copy)
	}
	out.Structs = nil
	for _, s := range ns.Structs {
		model := *s
		model.Fields = nil
		for _, f := range s.Fields {
			field := *f
			if f.HasDefault {
				value, err := r.ResolveDefault(ns.Name, f.Type, f.DefaultValue)
				if err != nil {
					return nil, err
				}
				field.DefaultValue = value
			}
			model.Fields = append(model.Fields, &field)
		}
		out.Structs = append(out.Structs, &model)
	}
	return &out, nil
}

// ResolvedDocument isolates literal substitution from other output directives.
// The lexer has already decoded escapes inside the enclosing quotes. Backends
// with their own literal formatters (e.g. Kotlin) must see the raw contents.
func (r *GenerateRequest) ResolvedDocument(quoteStrings bool) (*ast.Document, error) {
	doc := *r.Document
	doc.Namespaces = nil
	for _, ns := range r.Document.Namespaces {
		n, err := r.ResolvedNamespace(ns)
		if err != nil {
			return nil, err
		}
		if quoteStrings {
			for _, c := range n.Consts {
				c.Value = quoteLiteral(c.Type, c.Value)
			}
			for _, s := range n.Structs {
				for _, f := range s.Fields {
					if f.HasDefault {
						f.DefaultValue = quoteLiteral(f.Type, f.DefaultValue)
					}
				}
			}
		}
		doc.Namespaces = append(doc.Namespaces, n)
	}
	return &doc, nil
}

func quoteLiteral(t ast.Type, raw string) string {
	if b, ok := t.(*ast.BuiltinType); ok && b.Kind == ast.KindString && len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		return strconv.Quote(raw[1 : len(raw)-1])
	}
	return raw
}

// ValidateFileIdentifiers checks stems used verbatim as imports or header
// guards, including files referenced but not selected for generation.
func (r *GenerateRequest) ValidateFileIdentifiers(language string) error {
	check := func(stem string) error {
		if !fileIdentifier.MatchString(stem) || language == "Python" && stem == "__init__" {
			return i18n.Errorf("invalid %s IDL basename %q: use an identifier such as OrderTypes and update includes", "%s IDL 文件名 %q 无效，请使用 OrderTypes 之类的标识符并更新包含路径", language, stem)
		}
		return nil
	}
	if err := check(r.BaseName); err != nil {
		return err
	}
	if r.File != nil {
		for _, dep := range r.File.TransitiveDeps {
			if err := check(strings.TrimSuffix(filepath.Base(dep.Name), filepath.Ext(dep.Name))); err != nil {
				return err
			}
		}
	}
	return nil
}

var fileIdentifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
