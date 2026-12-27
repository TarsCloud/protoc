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

// Package php generates PHP code from Tars IDL
package php

import (
	"fmt"
	"path"
	"strings"

	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

// Generator generates PHP code
type Generator struct {
	baseDir string
}

// NewGenerator creates a new PHP generator
func NewGenerator(baseDir string) *Generator {
	return &Generator{baseDir: baseDir}
}

// NewCodeGenerator returns a compiler.CodeGenerator for PHP.
func NewCodeGenerator() compiler.CodeGenerator {
	return &compiler.FuncGenerator{
		LangName:        "php",
		LangDescription: "PHP 代码",
		LangFileExt:     ".php",
		GenerateFunc: func(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) error {
			switch req.Options["compat"] {
			case "tup", "wup":
				return generateTup(req, ctx)
			case "composer":
				return composer(req, ctx)
			}
			return standalone(req, ctx)
		},
	}
}

func (g *Generator) Generate(doc *ast.Document, baseName string) error {
	ctx := compiler.NewGeneratorContext(false)
	if err := standalone(&compiler.GenerateRequest{Document: doc, BaseName: baseName}, ctx); err != nil {
		return err
	}
	return ctx.FlushToDir(g.baseDir)
}

// Preserve the single-file layout and the public Servant/Proxy names while
// using the same phptars metadata and RPC implementation as Composer.
func standalone(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) error {
	for _, ns := range req.Document.MergedNamespaces() {
		ns, err := req.ResolvedNamespace(ns)
		if err != nil {
			return err
		}
		b := binding{ns: ns.Name, servant: ns.Name, standalone: true}
		var out strings.Builder
		marker, err := req.SourceMarker(path.Join(ns.Name, req.BaseName+".php"), "<?php //")
		if err != nil {
			return err
		}
		if marker == "" {
			marker = "<?php\n"
		}
		fmt.Fprintf(&out, "%snamespace %s;\n", marker, ns.Name)
		protocol := req.Options["compat"] == "protocol"
		if !protocol && len(ns.Interfaces) > 0 {
			out.WriteString(clientImports)
		}
		for _, e := range ns.Enums {
			out.WriteString(generateEnum(e))
		}
		for _, s := range ns.Structs {
			if protocol {
				b.protocolModel(&out, s)
			} else {
				out.Write(b.structure(s))
			}
		}
		for _, i := range ns.Interfaces {
			if protocol {
				protocolService(&out, i)
				continue
			}
			b.server = true
			out.Write(b.service(i))
			b.server = false
			out.Write(b.service(i))
		}
		if err := ctx.WriteFile(path.Join(ns.Name, req.BaseName+".php"), []byte(out.String())); err != nil {
			return err
		}
	}
	return nil
}

func generateEnum(e *ast.Enum) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("class %s\n{\n", e.Name))
	for _, m := range e.Members {
		sb.WriteString(fmt.Sprintf("    const %s = %d;\n", m.Name, m.Value))
	}
	sb.WriteString("}\n")

	return sb.String()
}
