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

// Package parser provides parsing for Tars IDL
package parser

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/lexer"
)

// Parser parses Tars IDL files into an AST, resolving #include directives with cycle detection,
// SourceTree abstraction, SourceSpan/comment preservation, and multi-error collection.
type Parser struct {
	input          string
	tokens         []lexer.Token
	pos            int
	fileName       string
	includePaths   []string
	sourceTree     SourceTree
	strictIncludes bool
	strictExplicit bool
	collector      ErrorCollector
	ownCollector   *ListErrorCollector

	document  *ast.Document
	currentNs *ast.Namespace

	// Type registry for resolving custom types & key[] declarations during parse.
	structs map[string]*ast.Struct
	enums   map[string]*ast.Enum

	// Shared include graph state across parent & child parsers.
	activeStack      []string
	visited          map[string]*ast.Document
	includedFileSet  map[string]bool
	includedNsAdded  map[*ast.Namespace]bool
	skipIncludeLoads bool
}

// NewParser creates a new Parser.
// Unlike earlier versions, Parse() uses `input` directly when non-empty instead of
// redundantly re-reading `fileName` from disk.
func NewParser(input string, fileName string, includePaths []string) *Parser {
	own := NewListErrorCollector()
	return &Parser{
		input:        input,
		fileName:     fileName,
		includePaths: includePaths,
		collector:    own,
		ownCollector: own,
		structs:      make(map[string]*ast.Struct),
		enums:        make(map[string]*ast.Enum),
	}
}

// NewParserWithSourceTree creates a Parser backed by a SourceTree (e.g. DiskSourceTree or MemorySourceTree).
func NewParserWithSourceTree(tree SourceTree, fileName string) *Parser {
	own := NewListErrorCollector()
	return &Parser{
		fileName:       fileName,
		sourceTree:     tree,
		strictIncludes: true,
		strictExplicit: true,
		collector:      own,
		ownCollector:   own,
		structs:        make(map[string]*ast.Struct),
		enums:          make(map[string]*ast.Enum),
	}
}

// SetSourceTree attaches a SourceTree for loading root and #include files.
func (p *Parser) SetSourceTree(tree SourceTree) {
	p.sourceTree = tree
	if tree != nil && !p.strictExplicit {
		p.strictIncludes = true
	}
}

// SetErrorCollector configures a custom ErrorCollector for errors and warnings.
func (p *Parser) SetErrorCollector(c ErrorCollector) {
	if c == nil {
		p.collector = p.ownCollector
		return
	}
	p.collector = c
}

// SetStrictIncludes controls whether missing #include files are reported as errors (true)
// or warnings (false). By default Parse() treats missing includes as errors, while ParseString()
// treats them as errors whenever includePaths or a SourceTree is configured.
func (p *Parser) SetStrictIncludes(strict bool) {
	p.strictIncludes = strict
	p.strictExplicit = true
}

// SetSkipIncludeLoads disables recursive parsing of #include files during Parse/ParseString
// (useful when an external Importer/DescriptorPool loads each file independently in topological order).
func (p *Parser) SetSkipIncludeLoads(skip bool) {
	p.skipIncludeLoads = skip
}

// Diagnostics returns all errors and warnings collected by the parser's default collector.
func (p *Parser) Diagnostics() []Diagnostic {
	if p.ownCollector == nil {
		return nil
	}
	out := make([]Diagnostic, len(p.ownCollector.Diagnostics))
	copy(out, p.ownCollector.Diagnostics)
	return out
}

// Errors returns only error diagnostics collected by the parser's default collector.
func (p *Parser) Errors() []Diagnostic {
	if p.ownCollector == nil {
		return nil
	}
	return p.ownCollector.Errors()
}

// Warnings returns only warning diagnostics collected by the parser's default collector.
func (p *Parser) Warnings() []Diagnostic {
	if p.ownCollector == nil {
		return nil
	}
	return p.ownCollector.Warnings()
}

// Parse parses the parser's input (or reads from SourceTree/disk if input is empty)
// and returns the AST. Missing #include files are reported as errors unless explicitly disabled.
func (p *Parser) Parse() (*ast.Document, error) {
	if !p.strictExplicit {
		p.strictIncludes = true
	}

	if p.input != "" {
		return p.parseInternal(p.input)
	}

	if !ValidSourcePath(p.fileName) {
		return nil, fmt.Errorf("invalid source path %q", p.fileName)
	}
	if p.sourceTree != nil {
		content, resolved, err := p.sourceTree.Open(p.fileName)
		if err != nil {
			p.addErrorAt(p.fileName, 0, 0, fmt.Sprintf(i18n.Of(p.collector).Text("failed to read file %s: %v", "读取文件 %s 失败: %v"), p.fileName, err))
			return nil, fmt.Errorf("failed to read file %s: %w", p.fileName, err)
		}
		if resolved != "" && p.fileName == "" {
			p.fileName = resolved
		}
		return p.parseInternal(string(content))
	}

	if p.fileName == "" {
		return p.parseInternal("")
	}

	content, err := os.ReadFile(p.fileName)
	if err != nil {
		p.addErrorAt(p.fileName, 0, 0, fmt.Sprintf(i18n.Of(p.collector).Text("failed to read file %s: %v", "读取文件 %s 失败: %v"), p.fileName, err))
		return nil, fmt.Errorf("failed to read file %s: %w", p.fileName, err)
	}
	return p.parseInternal(string(content))
}

// ParseString parses a string input directly.
func (p *Parser) ParseString(input string) (*ast.Document, error) {
	if !p.strictExplicit {
		// Treat missing includes as errors whenever include paths or a SourceTree were supplied.
		// When nil/empty with no SourceTree, warn instead so isolated in-memory snippet tests
		// referencing synthetic #include paths remain backward-compatible.
		p.strictIncludes = p.sourceTree != nil || p.includePaths != nil
	}
	return p.parseInternal(input)
}

func (p *Parser) parseInternal(input string) (*ast.Document, error) {
	if p.visited == nil {
		p.visited = make(map[string]*ast.Document)
	}
	if p.includedFileSet == nil {
		p.includedFileSet = make(map[string]bool)
	}
	if p.includedNsAdded == nil {
		p.includedNsAdded = make(map[*ast.Namespace]bool)
	}

	canonicalSelf := p.canonicalKey(p.fileName)
	if len(p.activeStack) == 0 && canonicalSelf != "" {
		p.activeStack = append(p.activeStack, canonicalSelf)
		defer func() {
			if len(p.activeStack) > 0 {
				p.activeStack = p.activeStack[:len(p.activeStack)-1]
			}
		}()
	}

	// Track whether this call created errors so nested parses can distinguish failures.
	beforeErrCount := p.errorCount()

	l := lexer.NewLexer(input)
	l.SetLanguage(string(i18n.Of(p.collector)))
	tokens, err := l.Tokenize()
	if err != nil {
		p.addErrorAt(p.fileName, 0, 0, err.Error())
		return nil, err
	}
	p.tokens = tokens
	p.pos = 0

	p.document = &ast.Document{
		FileName:        p.fileName,
		LeadingComments: l.FileLeadingComments(),
	}
	if len(tokens) > 0 {
		first := tokens[0]
		last := tokens[len(tokens)-1]
		p.document.Span = ast.SourceSpan{
			File:      p.fileName,
			StartLine: first.Line,
			StartCol:  first.Column,
			EndLine:   last.EndLine,
			EndCol:    last.EndColumn,
		}
	}

	for !p.isAtEnd() {
		if err := p.parseTopLevel(); err != nil {
			p.recordError(err)
			p.synchronizeTopLevel()
		}
	}

	if canonicalSelf != "" {
		p.visited[canonicalSelf] = p.document
	}

	if p.errorCount() > beforeErrCount {
		return p.document, p.buildError()
	}
	return p.document, nil
}

func (p *Parser) parseTopLevel() error {
	token := p.current()

	switch token.Type {
	case lexer.TOKEN_INCLUDE:
		return p.parseInclude()
	case lexer.TOKEN_MODULE, lexer.TOKEN_NAMESPACE:
		return p.parseNamespace()
	case lexer.TOKEN_SEMICOLON:
		p.advance()
		return nil
	case lexer.TOKEN_EOF:
		return nil
	default:
		return p.error(fmt.Sprintf(i18n.Of(p.collector).Text("expected namespace, module, or #include, got %s", "应为 namespace、module 或 #include，实际为 %s"), token))
	}
}

func (p *Parser) parseInclude() error {
	startTok := p.current()
	p.advance() // consume #include

	if !p.check(lexer.TOKEN_STRING_LITERAL) {
		return p.error(i18n.Of(p.collector).Text("expected string literal after #include", "#include 后缺少字符串字面量"))
	}

	pathTok := p.current()
	includePath := pathTok.Value
	if !ValidSourcePath(includePath) {
		return p.error(fmt.Sprintf(i18n.Of(p.collector).Text("invalid #include path %q", "无效的 #include 路径 %q"), includePath))
	}
	p.advance()

	decl := &ast.IncludeDecl{
		Path:             includePath,
		Span:             p.spanBetween(startTok, pathTok),
		LeadingComments:  startTok.LeadingComments,
		TrailingComments: pathTok.TrailingComments,
	}
	p.document.Includes = append(p.document.Includes, includePath)
	p.document.IncludeDecls = append(p.document.IncludeDecls, decl)

	if p.skipIncludeLoads {
		return nil
	}

	content, resolvedPath, err := p.loadIncludeFile(includePath)
	if err != nil {
		msg := fmt.Sprintf(i18n.Of(p.collector).Text("cannot resolve #include %q: %v", "无法解析 #include %q: %v"), includePath, err)
		if p.strictIncludes {
			p.addErrorAt(p.fileName, pathTok.Line, pathTok.Column, msg)
		} else {
			p.addWarningAt(p.fileName, pathTok.Line, pathTok.Column, msg)
		}
		return nil
	}

	decl.ResolvedPath = resolvedPath
	canonical := p.canonicalKey(resolvedPath)

	// Cycle detection via active include stack
	for idx, active := range p.activeStack {
		if active == canonical {
			chain := append(append([]string(nil), p.activeStack[idx:]...), canonical)
			p.addErrorAt(p.fileName, pathTok.Line, pathTok.Column,
				fmt.Sprintf(i18n.Of(p.collector).Text("circular #include detected: %s", "检测到循环包含: %s"), strings.Join(chain, " -> ")))
			return nil
		}
	}

	// Track included file for dependency generation
	if !p.includedFileSet[canonical] {
		p.includedFileSet[canonical] = true
		p.document.IncludedFiles = append(p.document.IncludedFiles, resolvedPath)
	}

	// Diamond include deduplication: already parsed cleanly earlier
	if cached, ok := p.visited[canonical]; ok {
		p.mergeIncludedDocument(cached)
		return nil
	}

	// Build include paths for child parser (include child's own dir first for relative sibling includes)
	childIncludePaths := p.includePaths
	if p.sourceTree == nil && resolvedPath != "" {
		childDir := filepath.Dir(resolvedPath)
		childIncludePaths = append([]string{childDir}, p.includePaths...)
	}

	subParser := &Parser{
		input:           string(content),
		fileName:        resolvedPath,
		includePaths:    childIncludePaths,
		sourceTree:      p.sourceTree,
		strictIncludes:  p.strictIncludes,
		strictExplicit:  true,
		collector:       p.collector,
		ownCollector:    p.ownCollector,
		structs:         p.structs,
		enums:           p.enums,
		activeStack:     append(append([]string(nil), p.activeStack...), canonical),
		visited:         p.visited,
		includedFileSet: make(map[string]bool),
		includedNsAdded: make(map[*ast.Namespace]bool),
	}

	subDoc, subErr := subParser.parseInternal(string(content))
	if subDoc != nil {
		p.mergeIncludedDocument(subDoc)
		for _, f := range subDoc.IncludedFiles {
			cKey := p.canonicalKey(f)
			if !p.includedFileSet[cKey] {
				p.includedFileSet[cKey] = true
				p.document.IncludedFiles = append(p.document.IncludedFiles, f)
			}
		}
	}
	if subErr != nil {
		// Child errors were already emitted to the shared ErrorCollector if ownCollector/collector
		// matched; ensure at least one error is recorded if a custom collector missed it.
		if p.ownCollector != nil && !p.ownCollector.HasErrors() {
			p.addErrorAt(resolvedPath, 0, 0, subErr.Error())
		}
	}

	return nil
}

func (p *Parser) mergeIncludedDocument(subDoc *ast.Document) {
	for _, ns := range subDoc.IncludedNamespaces {
		if !p.includedNsAdded[ns] {
			p.includedNsAdded[ns] = true
			p.document.IncludedNamespaces = append(p.document.IncludedNamespaces, ns)
		}
	}
	for _, ns := range subDoc.Namespaces {
		if !p.includedNsAdded[ns] {
			p.includedNsAdded[ns] = true
			p.document.IncludedNamespaces = append(p.document.IncludedNamespaces, ns)
		}
	}
}

func (p *Parser) loadIncludeFile(includePath string) ([]byte, string, error) {
	cleanInclude := strings.Trim(strings.TrimSpace(includePath), "\"")
	if cleanInclude == "" {
		return nil, "", fmt.Errorf("empty include path")
	}

	if p.sourceTree != nil {
		if data, resolved, err := p.sourceTree.Open(cleanInclude); err == nil {
			return data, resolved, nil
		}
		// Try relative to current file's virtual/disk directory if applicable
		if p.fileName != "" {
			dir := path.Dir(strings.ReplaceAll(p.fileName, "\\", "/"))
			if dir != "" && dir != "." {
				relCandidate := path.Join(dir, cleanInclude)
				if data, resolved, err := p.sourceTree.Open(relCandidate); err == nil {
					return data, resolved, nil
				}
			}
		}
		return nil, "", fmt.Errorf("%w: %s", ErrFileNotFound, cleanInclude)
	}

	resolvedPath := p.resolveIncludePath(cleanInclude)
	if resolvedPath == "" || !ValidSourcePath(resolvedPath) {
		return nil, "", fmt.Errorf("%w: %s", ErrFileNotFound, cleanInclude)
	}
	data, err := os.ReadFile(resolvedPath)
	if err != nil {
		return nil, "", err
	}
	return data, resolvedPath, nil
}

func (p *Parser) resolveIncludePath(includePath string) string {
	includePath = strings.Trim(includePath, "\"")

	// Try directory of current file first if present
	if p.fileName != "" {
		curDir := filepath.Dir(p.fileName)
		if curDir != "" && curDir != "." {
			candidate := filepath.Join(curDir, includePath)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate
			}
		}
	}

	// Try each include path
	for _, basePath := range p.includePaths {
		fullPath := filepath.Join(basePath, includePath)
		if info, err := os.Stat(fullPath); err == nil && !info.IsDir() {
			return fullPath
		}
	}

	// Try current working directory
	if info, err := os.Stat(includePath); err == nil && !info.IsDir() {
		return includePath
	}

	return ""
}

func (p *Parser) canonicalKey(filePath string) string {
	if filePath == "" {
		return ""
	}
	if _, ok := p.sourceTree.(*MemorySourceTree); ok {
		return normalizeVirtualPath(filePath)
	}
	if dst, ok := p.sourceTree.(*DiskSourceTree); ok {
		if diskPath, found := dst.VirtualFileToDiskFile(filePath); found {
			return filepath.Clean(diskPath)
		}
	}
	if _, err := os.Stat(filePath); err == nil {
		if abs, absErr := filepath.Abs(filePath); absErr == nil {
			return filepath.Clean(abs)
		}
	}
	if len(p.includePaths) > 0 {
		for _, base := range p.includePaths {
			cand := filepath.Join(base, filePath)
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				if abs, absErr := filepath.Abs(cand); absErr == nil {
					return filepath.Clean(abs)
				}
				return filepath.Clean(cand)
			}
		}
	}
	return filepath.Clean(filePath)
}

func (p *Parser) parseNamespace() error {
	startTok := p.current()
	p.advance() // consume 'namespace' or 'module'

	if !p.check(lexer.TOKEN_IDENTIFIER) {
		return p.error(i18n.Of(p.collector).Text("expected namespace name", "缺少命名空间名称"))
	}

	name := p.current().Value
	p.advance()

	if !p.consume(lexer.TOKEN_LBRACE) {
		return p.error(i18n.Of(p.collector).Text("expected '{' after namespace name", "命名空间名称后缺少 '{'"))
	}

	ns := &ast.Namespace{
		Name:            name,
		LeadingComments: startTok.LeadingComments,
	}
	p.currentNs = ns

	for !p.check(lexer.TOKEN_RBRACE) && !p.isAtEnd() {
		if err := p.parseNamespaceContent(); err != nil {
			p.recordError(err)
			p.synchronizeNamespace()
		}
	}

	endTok := p.current()
	if !p.consume(lexer.TOKEN_RBRACE) {
		p.currentNs = nil
		p.document.Namespaces = append(p.document.Namespaces, ns)
		return p.error(i18n.Of(p.collector).Text("expected '}' at end of namespace", "命名空间末尾缺少 '}'"))
	}

	// Optional semicolon after namespace
	if p.check(lexer.TOKEN_SEMICOLON) {
		endTok = p.current()
		p.advance()
	}

	ns.Span = p.spanBetween(startTok, endTok)
	ns.TrailingComments = endTok.TrailingComments

	p.document.Namespaces = append(p.document.Namespaces, ns)
	p.currentNs = nil

	return nil
}

func (p *Parser) parseNamespaceContent() error {
	token := p.current()

	switch token.Type {
	case lexer.TOKEN_STRUCT:
		return p.parseStruct()
	case lexer.TOKEN_ENUM:
		return p.parseEnum()
	case lexer.TOKEN_CONST:
		return p.parseConst()
	case lexer.TOKEN_INTERFACE:
		return p.parseInterface()
	case lexer.TOKEN_KEY:
		return p.parseKey()
	case lexer.TOKEN_SEMICOLON:
		p.advance()
		return nil
	default:
		return p.error(fmt.Sprintf(i18n.Of(p.collector).Text("unexpected token in namespace: %s", "命名空间中出现意外的标记: %s"), token))
	}
}

func (p *Parser) parseStruct() error {
	startTok := p.current()
	p.advance() // consume 'struct'

	if !p.check(lexer.TOKEN_IDENTIFIER) {
		return p.error(i18n.Of(p.collector).Text("expected struct name", "缺少结构体名称"))
	}

	name := p.current().Value
	p.advance()

	if !p.consume(lexer.TOKEN_LBRACE) {
		return p.error(i18n.Of(p.collector).Text("expected '{' after struct name", "结构体名称后缺少 '{'"))
	}

	s := &ast.Struct{
		Name:            name,
		SID:             p.currentNs.Name + "::" + name,
		LeadingComments: startTok.LeadingComments,
	}

	for !p.check(lexer.TOKEN_RBRACE) && !p.isAtEnd() {
		field, err := p.parseField()
		if err != nil {
			p.recordError(err)
			p.synchronizeToMemberEnd()
			continue
		}
		if field != nil {
			s.Fields = append(s.Fields, field)
		}
	}

	endTok := p.current()
	if !p.consume(lexer.TOKEN_RBRACE) {
		return p.error(i18n.Of(p.collector).Text("expected '}' at end of struct", "结构体末尾缺少 '}'"))
	}

	if p.check(lexer.TOKEN_SEMICOLON) {
		endTok = p.current()
		p.advance()
	}

	s.Span = p.spanBetween(startTok, endTok)
	s.TrailingComments = endTok.TrailingComments

	p.currentNs.Structs = append(p.currentNs.Structs, s)
	p.structs[s.SID] = s
	p.structs[name] = s

	return nil
}

func (p *Parser) parseField() (*ast.Field, error) {
	// Field format: tag require/optional type name [= default];
	if p.check(lexer.TOKEN_SEMICOLON) {
		p.advance()
		return nil, nil
	}
	if !p.check(lexer.TOKEN_INTEGER) {
		return nil, p.error(i18n.Of(p.collector).Text("expected field tag number", "缺少字段标签编号"))
	}

	startTok := p.current()
	tag, err := strconv.Atoi(startTok.Value)
	if err != nil {
		return nil, p.error(fmt.Sprintf(i18n.Of(p.collector).Text("invalid tag number: %s", "无效的标签编号: %s"), startTok.Value))
	}
	p.advance()

	// require or optional
	isRequired := true
	if p.check(lexer.TOKEN_REQUIRE) {
		p.advance()
		isRequired = true
	} else if p.check(lexer.TOKEN_OPTIONAL) {
		p.advance()
		isRequired = false
	} else {
		return nil, p.error(i18n.Of(p.collector).Text("expected 'require' or 'optional'", "应为 'require' 或 'optional'"))
	}

	// Type
	fieldType, err := p.parseType()
	if err != nil {
		return nil, err
	}

	// Name
	if !p.check(lexer.TOKEN_IDENTIFIER) {
		return nil, p.error(i18n.Of(p.collector).Text("expected field name", "缺少字段名称"))
	}
	name := p.current().Value
	p.advance()

	// Check for array syntax: name[size]
	if p.check(lexer.TOKEN_LBRACKET) {
		p.advance()
		if !p.check(lexer.TOKEN_INTEGER) {
			return nil, p.error(i18n.Of(p.collector).Text("expected array size", "缺少数组长度"))
		}
		size, _ := strconv.Atoi(p.current().Value)
		p.advance()
		if !p.consume(lexer.TOKEN_RBRACKET) {
			return nil, p.error(i18n.Of(p.collector).Text("expected ']'", "缺少 ']'"))
		}
		fieldType = &ast.VectorType{
			ElementType: fieldType,
			ArraySize:   size,
			IsArray:     true,
		}
	}

	field := &ast.Field{
		Tag:             tag,
		IsRequired:      isRequired,
		Type:            fieldType,
		Name:            name,
		LeadingComments: startTok.LeadingComments,
	}

	// Optional default value
	if p.check(lexer.TOKEN_EQUALS) {
		p.advance()
		defaultValue, err := p.parseConstValue()
		if err != nil {
			return nil, err
		}
		field.HasDefault = true
		field.DefaultValue = defaultValue
	}

	endTok := p.current()
	if !p.consume(lexer.TOKEN_SEMICOLON) {
		return nil, p.error(i18n.Of(p.collector).Text("expected ';' after field", "字段后缺少 ';'"))
	}

	field.Span = p.spanBetween(startTok, endTok)
	field.TrailingComments = endTok.TrailingComments

	return field, nil
}

func (p *Parser) parseType() (ast.Type, error) {
	// Check for unsigned
	isUnsigned := false
	if p.check(lexer.TOKEN_UNSIGNED) {
		isUnsigned = true
		p.advance()
	}

	token := p.current()

	switch token.Type {
	case lexer.TOKEN_VOID:
		p.advance()
		return &ast.BuiltinType{Kind: ast.KindVoid}, nil
	case lexer.TOKEN_BOOL:
		p.advance()
		return &ast.BuiltinType{Kind: ast.KindBool, IsUnsigned: isUnsigned}, nil
	case lexer.TOKEN_BYTE:
		p.advance()
		if isUnsigned {
			return &ast.BuiltinType{Kind: ast.KindShort, IsUnsigned: true}, nil
		}
		return &ast.BuiltinType{Kind: ast.KindByte, IsUnsigned: isUnsigned}, nil
	case lexer.TOKEN_SHORT:
		p.advance()
		if isUnsigned {
			return &ast.BuiltinType{Kind: ast.KindInt, IsUnsigned: true}, nil
		}
		return &ast.BuiltinType{Kind: ast.KindShort, IsUnsigned: isUnsigned}, nil
	case lexer.TOKEN_INT:
		p.advance()
		if isUnsigned {
			return &ast.BuiltinType{Kind: ast.KindLong, IsUnsigned: true}, nil
		}
		return &ast.BuiltinType{Kind: ast.KindInt, IsUnsigned: isUnsigned}, nil
	case lexer.TOKEN_LONG:
		p.advance()
		return &ast.BuiltinType{Kind: ast.KindLong, IsUnsigned: isUnsigned}, nil
	case lexer.TOKEN_FLOAT:
		p.advance()
		return &ast.BuiltinType{Kind: ast.KindFloat, IsUnsigned: isUnsigned}, nil
	case lexer.TOKEN_DOUBLE:
		p.advance()
		return &ast.BuiltinType{Kind: ast.KindDouble, IsUnsigned: isUnsigned}, nil
	case lexer.TOKEN_STRING:
		p.advance()
		return &ast.BuiltinType{Kind: ast.KindString}, nil
	case lexer.TOKEN_VECTOR:
		return p.parseVectorType()
	case lexer.TOKEN_MAP:
		return p.parseMapType()
	case lexer.TOKEN_IDENTIFIER:
		return p.parseCustomType()
	default:
		return nil, p.error(fmt.Sprintf(i18n.Of(p.collector).Text("expected type, got %s", "应为类型，实际为 %s"), token))
	}
}

func (p *Parser) parseVectorType() (ast.Type, error) {
	p.advance() // consume 'vector'

	if !p.consume(lexer.TOKEN_LANGLE) {
		return nil, p.error(i18n.Of(p.collector).Text("expected '<' after vector", "vector 后缺少 '<'"))
	}

	elemType, err := p.parseType()
	if err != nil {
		return nil, err
	}

	if !p.consume(lexer.TOKEN_RANGLE) {
		return nil, p.error(i18n.Of(p.collector).Text("expected '>' after vector element type", "vector 元素类型后缺少 '>'"))
	}

	return &ast.VectorType{ElementType: elemType}, nil
}

func (p *Parser) parseMapType() (ast.Type, error) {
	p.advance() // consume 'map'

	if !p.consume(lexer.TOKEN_LANGLE) {
		return nil, p.error(i18n.Of(p.collector).Text("expected '<' after map", "map 后缺少 '<'"))
	}

	keyType, err := p.parseType()
	if err != nil {
		return nil, err
	}

	if !p.consume(lexer.TOKEN_COMMA) {
		return nil, p.error(i18n.Of(p.collector).Text("expected ',' in map type", "map 类型中缺少 ','"))
	}

	valueType, err := p.parseType()
	if err != nil {
		return nil, err
	}

	if !p.consume(lexer.TOKEN_RANGLE) {
		return nil, p.error(i18n.Of(p.collector).Text("expected '>' after map value type", "map 值类型后缺少 '>'"))
	}

	return &ast.MapType{KeyType: keyType, ValueType: valueType}, nil
}

func (p *Parser) parseCustomType() (ast.Type, error) {
	startTok := p.current()
	endTok := startTok
	var parts []string
	parts = append(parts, startTok.Value)
	p.advance()

	for p.check(lexer.TOKEN_SCOPE) {
		p.advance()
		if !p.check(lexer.TOKEN_IDENTIFIER) {
			return nil, p.error(i18n.Of(p.collector).Text("expected identifier after '::'", "'::' 后缺少标识符"))
		}
		endTok = p.current()
		parts = append(parts, endTok.Value)
		p.advance()
	}

	fullName := strings.Join(parts, "::")
	typeName := parts[len(parts)-1]
	namespace := ""
	if len(parts) > 1 {
		namespace = strings.Join(parts[:len(parts)-1], "::")
	}

	return &ast.CustomType{
		Name:      fullName,
		Namespace: namespace,
		TypeName_: typeName,
		Span:      p.spanBetween(startTok, endTok),
	}, nil
}

func (p *Parser) parseEnum() error {
	startTok := p.current()
	p.advance() // consume 'enum'

	if !p.check(lexer.TOKEN_IDENTIFIER) {
		return p.error(i18n.Of(p.collector).Text("expected enum name", "缺少枚举名称"))
	}

	name := p.current().Value
	p.advance()

	if !p.consume(lexer.TOKEN_LBRACE) {
		return p.error(i18n.Of(p.collector).Text("expected '{' after enum name", "枚举名称后缺少 '{'"))
	}

	e := &ast.Enum{
		Name:            name,
		SID:             p.currentNs.Name + "::" + name,
		LeadingComments: startTok.LeadingComments,
	}

	var nextValue int64 = 0
	for !p.check(lexer.TOKEN_RBRACE) && !p.isAtEnd() {
		if !p.check(lexer.TOKEN_IDENTIFIER) {
			if p.check(lexer.TOKEN_COMMA) {
				p.advance()
				continue
			}
			break
		}

		memberStart := p.current()
		memberEnd := memberStart
		memberName := memberStart.Value
		p.advance()

		member := &ast.EnumMember{
			Name:            memberName,
			LeadingComments: memberStart.LeadingComments,
		}

		if p.check(lexer.TOKEN_EQUALS) {
			p.advance()
			if p.check(lexer.TOKEN_INTEGER) {
				memberEnd = p.current()
				val, err := strconv.ParseInt(memberEnd.Value, 0, 64)
				if err != nil {
					return p.error(fmt.Sprintf(i18n.Of(p.collector).Text("invalid enum integer %q", "无效的枚举整数 %q"), memberEnd.Value))
				}
				p.advance()
				member.HasValue = true
				member.Value = val
				nextValue = val + 1
			} else if p.check(lexer.TOKEN_IDENTIFIER) {
				memberEnd = p.current()
				refName := memberEnd.Value
				p.advance()
				found := false
				for _, prev := range e.Members {
					if prev.Name == refName {
						member.HasValue = true
						member.Value = prev.Value
						nextValue = prev.Value + 1
						found = true
						break
					}
				}
				if !found {
					return p.error(fmt.Sprintf(i18n.Of(p.collector).Text("unknown enum member reference: %s", "引用了未知的枚举成员: %s"), refName))
				}
			} else {
				return p.error(i18n.Of(p.collector).Text("expected integer value or enum member for enum value", "枚举值应为整数或枚举成员"))
			}
		} else {
			member.HasValue = true
			member.Value = nextValue
			nextValue++
		}

		trailing := memberEnd.TrailingComments
		if p.check(lexer.TOKEN_COMMA) {
			commaTok := p.current()
			if commaTok.TrailingComments != "" {
				if trailing != "" {
					trailing += "\n" + commaTok.TrailingComments
				} else {
					trailing = commaTok.TrailingComments
				}
			}
			p.advance()
			member.Span = p.spanBetween(memberStart, memberEnd)
			member.TrailingComments = trailing
			e.Members = append(e.Members, member)
			continue
		}

		member.Span = p.spanBetween(memberStart, memberEnd)
		member.TrailingComments = trailing
		e.Members = append(e.Members, member)
		break
	}

	endTok := p.current()
	if !p.consume(lexer.TOKEN_RBRACE) {
		return p.error(i18n.Of(p.collector).Text("expected '}' at end of enum", "枚举末尾缺少 '}'"))
	}

	if p.check(lexer.TOKEN_SEMICOLON) {
		endTok = p.current()
		p.advance()
	}

	e.Span = p.spanBetween(startTok, endTok)
	e.TrailingComments = endTok.TrailingComments

	p.currentNs.Enums = append(p.currentNs.Enums, e)
	p.enums[e.SID] = e
	p.enums[name] = e

	return nil
}

func (p *Parser) parseConst() error {
	startTok := p.current()
	p.advance() // consume 'const'

	constType, err := p.parseType()
	if err != nil {
		return err
	}

	if !p.check(lexer.TOKEN_IDENTIFIER) {
		return p.error(i18n.Of(p.collector).Text("expected const name", "缺少常量名称"))
	}
	name := p.current().Value
	p.advance()

	if !p.consume(lexer.TOKEN_EQUALS) {
		return p.error(i18n.Of(p.collector).Text("expected '=' after const name", "常量名称后缺少 '='"))
	}

	value, err := p.parseConstValue()
	if err != nil {
		return err
	}

	endTok := p.current()
	if !p.consume(lexer.TOKEN_SEMICOLON) {
		return p.error(i18n.Of(p.collector).Text("expected ';' after const", "常量声明后缺少 ';'"))
	}

	c := &ast.Const{
		Type:             constType,
		Name:             name,
		Value:            value,
		Span:             p.spanBetween(startTok, endTok),
		LeadingComments:  startTok.LeadingComments,
		TrailingComments: endTok.TrailingComments,
	}

	p.currentNs.Consts = append(p.currentNs.Consts, c)

	return nil
}

func (p *Parser) parseConstValue() (string, error) {
	token := p.current()

	switch token.Type {
	case lexer.TOKEN_INTEGER, lexer.TOKEN_FLOAT_LITERAL:
		// Preserve the IDL base-0 interpretation even in languages without
		// C-style octal literals (or where 010 means decimal ten).
		digits := strings.TrimLeft(token.Value, "+-")
		if token.Type == lexer.TOKEN_INTEGER && len(digits) > 1 && digits[0] == '0' && digits[1] != 'x' && digits[1] != 'X' {
			n, err := strconv.ParseInt(token.Value, 0, 64)
			if err != nil {
				return "", p.error(fmt.Sprintf(i18n.Of(p.collector).Text("invalid octal integer %q", "无效的八进制整数 %q"), token.Value))
			}
			p.advance()
			return strconv.FormatInt(n, 10), nil
		}
		p.advance()
		return token.Value, nil
	case lexer.TOKEN_STRING_LITERAL:
		p.advance()
		return "\"" + token.Value + "\"", nil
	case lexer.TOKEN_TRUE:
		p.advance()
		return "true", nil
	case lexer.TOKEN_FALSE:
		p.advance()
		return "false", nil
	case lexer.TOKEN_IDENTIFIER:
		// Could be enum value or const identifier
		var parts []string
		parts = append(parts, p.current().Value)
		p.advance()
		for p.check(lexer.TOKEN_SCOPE) {
			p.advance()
			if p.check(lexer.TOKEN_IDENTIFIER) {
				parts = append(parts, p.current().Value)
				p.advance()
			}
		}
		return strings.Join(parts, "::"), nil
	default:
		return "", p.error(i18n.Of(p.collector).Text("expected constant value", "缺少常量值"))
	}
}

func (p *Parser) parseInterface() error {
	startTok := p.current()
	p.advance() // consume 'interface'

	if !p.check(lexer.TOKEN_IDENTIFIER) {
		return p.error(i18n.Of(p.collector).Text("expected interface name", "缺少接口名称"))
	}

	name := p.current().Value
	p.advance()

	if !p.consume(lexer.TOKEN_LBRACE) {
		return p.error(i18n.Of(p.collector).Text("expected '{' after interface name", "接口名称后缺少 '{'"))
	}

	iface := &ast.Interface{
		Name:            name,
		LeadingComments: startTok.LeadingComments,
	}

	for !p.check(lexer.TOKEN_RBRACE) && !p.isAtEnd() {
		op, err := p.parseOperation()
		if err != nil {
			p.recordError(err)
			p.synchronizeToMemberEnd()
			continue
		}
		if op != nil {
			iface.Operations = append(iface.Operations, op)
		}
	}

	endTok := p.current()
	if !p.consume(lexer.TOKEN_RBRACE) {
		return p.error(i18n.Of(p.collector).Text("expected '}' at end of interface", "接口末尾缺少 '}'"))
	}

	if p.check(lexer.TOKEN_SEMICOLON) {
		endTok = p.current()
		p.advance()
	}

	iface.Span = p.spanBetween(startTok, endTok)
	iface.TrailingComments = endTok.TrailingComments

	p.currentNs.Interfaces = append(p.currentNs.Interfaces, iface)

	return nil
}

func (p *Parser) parseOperation() (*ast.Operation, error) {
	if p.check(lexer.TOKEN_SEMICOLON) {
		p.advance()
		return nil, nil
	}

	startTok := p.current()

	// Return type
	returnType, err := p.parseType()
	if err != nil {
		return nil, err
	}

	// Operation name
	if !p.check(lexer.TOKEN_IDENTIFIER) {
		return nil, p.error(i18n.Of(p.collector).Text("expected operation name", "缺少方法名称"))
	}
	name := p.current().Value
	p.advance()

	if !p.consume(lexer.TOKEN_LPAREN) {
		return nil, p.error(i18n.Of(p.collector).Text("expected '(' after operation name", "方法名称后缺少 '('"))
	}

	op := &ast.Operation{
		Name:            name,
		ReturnType:      returnType,
		LeadingComments: startTok.LeadingComments,
	}

	// Parameters
	for !p.check(lexer.TOKEN_RPAREN) && !p.isAtEnd() {
		param, err := p.parseParam()
		if err != nil {
			return nil, err
		}
		op.Params = append(op.Params, param)

		if !p.check(lexer.TOKEN_COMMA) {
			break
		}
		p.advance()
	}

	if !p.consume(lexer.TOKEN_RPAREN) {
		return nil, p.error(i18n.Of(p.collector).Text("expected ')' after parameters", "参数后缺少 ')'"))
	}

	endTok := p.current()
	if !p.consume(lexer.TOKEN_SEMICOLON) {
		return nil, p.error(i18n.Of(p.collector).Text("expected ';' after operation", "方法后缺少 ';'"))
	}

	op.Span = p.spanBetween(startTok, endTok)
	op.TrailingComments = endTok.TrailingComments

	return op, nil
}

func (p *Parser) parseParam() (*ast.ParamDecl, error) {
	startTok := p.current()
	isOut := false
	isRouteKey := false

	if p.check(lexer.TOKEN_OUT) {
		isOut = true
		p.advance()
	} else if p.check(lexer.TOKEN_ROUTEKEY) {
		isRouteKey = true
		p.advance()
	}

	paramType, err := p.parseType()
	if err != nil {
		return nil, err
	}

	if !p.check(lexer.TOKEN_IDENTIFIER) {
		return nil, p.error(i18n.Of(p.collector).Text("expected parameter name", "缺少参数名称"))
	}
	nameTok := p.current()
	name := nameTok.Value
	p.advance()

	return &ast.ParamDecl{
		Type:             paramType,
		Name:             name,
		IsOut:            isOut,
		IsRouteKey:       isRouteKey,
		Span:             p.spanBetween(startTok, nameTok),
		LeadingComments:  startTok.LeadingComments,
		TrailingComments: nameTok.TrailingComments,
	}, nil
}

func (p *Parser) parseKey() error {
	startTok := p.current()
	p.advance() // consume 'key'

	if !p.consume(lexer.TOKEN_LBRACKET) {
		return p.error(i18n.Of(p.collector).Text("expected '[' after key", "key 后缺少 '['"))
	}

	// struct name
	if !p.check(lexer.TOKEN_IDENTIFIER) {
		return p.error(i18n.Of(p.collector).Text("expected struct name in key", "key 中缺少结构体名称"))
	}
	structName := p.current().Value
	p.advance()

	// Handle scoped names
	for p.check(lexer.TOKEN_SCOPE) {
		p.advance()
		if p.check(lexer.TOKEN_IDENTIFIER) {
			structName += "::" + p.current().Value
			p.advance()
		}
	}

	if !p.consume(lexer.TOKEN_COMMA) {
		return p.error(i18n.Of(p.collector).Text("expected ',' after struct name in key", "key 中结构体名称后缺少 ','"))
	}

	// Key fields
	var keys []string
	for !p.check(lexer.TOKEN_RBRACKET) && !p.isAtEnd() {
		if !p.check(lexer.TOKEN_IDENTIFIER) {
			return p.error(i18n.Of(p.collector).Text("expected field name in key", "key 中缺少字段名称"))
		}
		keys = append(keys, p.current().Value)
		p.advance()

		if !p.check(lexer.TOKEN_COMMA) {
			break
		}
		p.advance()
	}

	endTok := p.current()
	if !p.consume(lexer.TOKEN_RBRACKET) {
		return p.error(i18n.Of(p.collector).Text("expected ']' at end of key", "key 末尾缺少 ']'"))
	}

	if p.check(lexer.TOKEN_SEMICOLON) {
		endTok = p.current()
		p.advance()
	}

	kd := &ast.KeyDecl{
		StructName:       structName,
		Fields:           keys,
		Span:             p.spanBetween(startTok, endTok),
		LeadingComments:  startTok.LeadingComments,
		TrailingComments: endTok.TrailingComments,
	}
	p.currentNs.KeyDecls = append(p.currentNs.KeyDecls, kd)

	// Find and update the struct (prefer same-namespace scoped lookup first)
	if s, ok := p.structs[p.currentNs.Name+"::"+structName]; ok {
		s.Keys = keys
	} else if s, ok := p.structs[structName]; ok {
		s.Keys = keys
	}

	return nil
}

// Synchronization helpers for multi-error recovery

func (p *Parser) synchronizeTopLevel() {
	if p.isAtEnd() {
		return
	}
	p.advance()
	for !p.isAtEnd() {
		switch p.current().Type {
		case lexer.TOKEN_INCLUDE, lexer.TOKEN_MODULE, lexer.TOKEN_NAMESPACE:
			return
		}
		p.advance()
	}
}

func (p *Parser) synchronizeNamespace() {
	if p.isAtEnd() || p.check(lexer.TOKEN_RBRACE) {
		return
	}
	p.advance()
	for !p.isAtEnd() {
		switch p.current().Type {
		case lexer.TOKEN_RBRACE, lexer.TOKEN_STRUCT, lexer.TOKEN_ENUM,
			lexer.TOKEN_CONST, lexer.TOKEN_INTERFACE, lexer.TOKEN_KEY:
			return
		case lexer.TOKEN_SEMICOLON:
			p.advance()
			return
		}
		p.advance()
	}
}

func (p *Parser) synchronizeToMemberEnd() {
	if p.isAtEnd() || p.check(lexer.TOKEN_RBRACE) {
		return
	}
	p.advance()
	for !p.isAtEnd() {
		if p.check(lexer.TOKEN_SEMICOLON) {
			p.advance()
			return
		}
		if p.check(lexer.TOKEN_RBRACE) {
			return
		}
		p.advance()
	}
}

// Helper methods

func (p *Parser) current() lexer.Token {
	if p.pos >= len(p.tokens) {
		return lexer.Token{Type: lexer.TOKEN_EOF}
	}
	return p.tokens[p.pos]
}

func (p *Parser) advance() {
	if p.pos < len(p.tokens) {
		p.pos++
	}
}

func (p *Parser) check(t lexer.TokenType) bool {
	return p.current().Type == t
}

func (p *Parser) consume(t lexer.TokenType) bool {
	if p.check(t) {
		p.advance()
		return true
	}
	return false
}

func (p *Parser) isAtEnd() bool {
	return p.current().Type == lexer.TOKEN_EOF
}

func (p *Parser) spanBetween(start, end lexer.Token) ast.SourceSpan {
	endLine := end.EndLine
	endCol := end.EndColumn
	if endLine == 0 {
		endLine = end.Line
		endCol = end.Column
	}
	return ast.SourceSpan{
		File:      p.fileName,
		StartLine: start.Line,
		StartCol:  start.Column,
		EndLine:   endLine,
		EndCol:    endCol,
	}
}

type parseErr struct {
	file string
	line int
	col  int
	msg  string
}

func (e *parseErr) Error() string {
	return fmt.Sprintf("%s:%d:%d: %s", e.file, e.line, e.col, e.msg)
}

func (p *Parser) error(msg string) error {
	token := p.current()
	return &parseErr{
		file: p.fileName,
		line: token.Line,
		col:  token.Column,
		msg:  msg,
	}
}

func (p *Parser) recordError(err error) {
	if err == nil {
		return
	}
	if pe, ok := err.(*parseErr); ok {
		p.addErrorAt(pe.file, pe.line, pe.col, pe.msg)
		return
	}
	p.addErrorAt(p.fileName, p.current().Line, p.current().Column, err.Error())
}

func (p *Parser) addErrorAt(file string, line, col int, msg string) {
	if p.collector != nil {
		p.collector.AddError(file, line, col, msg)
	}
	if p.ownCollector != nil && p.collector != p.ownCollector {
		p.ownCollector.AddError(file, line, col, msg)
	}
}

func (p *Parser) addWarningAt(file string, line, col int, msg string) {
	if p.collector != nil {
		p.collector.AddWarning(file, line, col, msg)
	}
	if p.ownCollector != nil && p.collector != p.ownCollector {
		p.ownCollector.AddWarning(file, line, col, msg)
	}
}

func (p *Parser) errorCount() int {
	if p.ownCollector == nil {
		return 0
	}
	return len(p.ownCollector.Errors())
}

func (p *Parser) buildError() error {
	if p.ownCollector != nil {
		return p.ownCollector.Err()
	}
	return nil
}
