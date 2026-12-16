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
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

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
		return fmt.Errorf("create staging dir: %w", err)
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

	for _, rel := range relPaths {
		data, err := os.ReadFile(filepath.Join(tmpDir, filepath.FromSlash(rel)))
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
		return fmt.Errorf("generator %q has no GenerateFunc", f.LangName)
	}
	return f.GenerateFunc(req, ctx)
}

// ResolveLiteral follows visible IDL constants before a backend formats a
// default value. Enum members and literals are returned unchanged.
func (r *GenerateRequest) ResolveLiteral(namespace, value string) (string, error) {
	if r.Pool == nil {
		return value, nil
	}
	seen := make(map[*ast.Const]bool)
	for {
		c := r.Pool.lookupConst(r.File, namespace, value)
		if c == nil {
			return value, nil
		}
		if seen[c] {
			return "", fmt.Errorf("cyclic constant reference %s in %s", value, namespace)
		}
		seen[c] = true
		if ns, _, ok := strings.Cut(value, "::"); ok {
			namespace = ns
		}
		value = c.Value
	}
}

// ResolvedNamespace gives generators a private view of literal values without
// rewriting the shared syntax tree used by subsequent output directives.
func (r *GenerateRequest) ResolvedNamespace(ns *ast.Namespace) (*ast.Namespace, error) {
	out := *ns
	out.Consts = nil
	for _, c := range ns.Consts {
		value, err := r.ResolveLiteral(ns.Name, c.Value)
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
				value, err := r.ResolveLiteral(ns.Name, f.DefaultValue)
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
