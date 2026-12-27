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

package compiler

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/internal/output"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/parser"
)

// DescriptorSetFormatVersion versions the serialized FileDescriptorSet JSON format.
const DescriptorSetFormatVersion = "1.0"

// SourceLocation stores optional source span and doc comments for --include_source_info.
type SourceLocation struct {
	Span             ast.SourceSpan `json:"span,omitempty"`
	LeadingComments  string         `json:"leading_comments,omitempty"`
	TrailingComments string         `json:"trailing_comments,omitempty"`
}

// TypeRefData is the JSON-serializable representation of any ast.Type.
type TypeRefData struct {
	Kind            string       `json:"kind"` // "builtin", "vector", "map", "custom"
	Builtin         string       `json:"builtin,omitempty"`
	IsUnsigned      bool         `json:"is_unsigned,omitempty"`
	ElementType     *TypeRefData `json:"element_type,omitempty"`
	ArraySize       int          `json:"array_size,omitempty"`
	IsArray         bool         `json:"is_array,omitempty"`
	KeyType         *TypeRefData `json:"key_type,omitempty"`
	ValueType       *TypeRefData `json:"value_type,omitempty"`
	CustomName      string       `json:"custom_name,omitempty"`
	CustomNamespace string       `json:"custom_namespace,omitempty"`
	CustomTypeName  string       `json:"custom_type_name,omitempty"`
	ResolvedKind    string       `json:"resolved_kind,omitempty"`
	ResolvedSID     string       `json:"resolved_sid,omitempty"`
}

// FieldDescriptorData is the JSON-serializable form of ast.Field.
type FieldDescriptorData struct {
	Tag          int             `json:"tag"`
	IsRequired   bool            `json:"is_required"`
	Type         *TypeRefData    `json:"type"`
	Name         string          `json:"name"`
	HasDefault   bool            `json:"has_default,omitempty"`
	DefaultValue string          `json:"default_value,omitempty"`
	Source       *SourceLocation `json:"source,omitempty"`
}

// StructDescriptorData is the JSON-serializable form of ast.Struct.
type StructDescriptorData struct {
	Name   string                 `json:"name"`
	SID    string                 `json:"sid"`
	Fields []*FieldDescriptorData `json:"fields,omitempty"`
	Keys   []string               `json:"keys,omitempty"`
	Source *SourceLocation        `json:"source,omitempty"`
}

// EnumMemberDescriptorData is the JSON-serializable form of ast.EnumMember.
type EnumMemberDescriptorData struct {
	Name     string          `json:"name"`
	HasValue bool            `json:"has_value,omitempty"`
	Value    int64           `json:"value"`
	Source   *SourceLocation `json:"source,omitempty"`
}

// EnumDescriptorData is the JSON-serializable form of ast.Enum.
type EnumDescriptorData struct {
	Name    string                      `json:"name"`
	SID     string                      `json:"sid"`
	Members []*EnumMemberDescriptorData `json:"members,omitempty"`
	Source  *SourceLocation             `json:"source,omitempty"`
}

// ConstDescriptorData is the JSON-serializable form of ast.Const.
type ConstDescriptorData struct {
	Type   *TypeRefData    `json:"type"`
	Name   string          `json:"name"`
	Value  string          `json:"value"`
	Source *SourceLocation `json:"source,omitempty"`
}

// ParamDescriptorData is the JSON-serializable form of ast.ParamDecl.
type ParamDescriptorData struct {
	Type       *TypeRefData    `json:"type"`
	Name       string          `json:"name"`
	IsOut      bool            `json:"is_out,omitempty"`
	IsRouteKey bool            `json:"is_route_key,omitempty"`
	Source     *SourceLocation `json:"source,omitempty"`
}

// OperationDescriptorData is the JSON-serializable form of ast.Operation.
type OperationDescriptorData struct {
	Name       string                 `json:"name"`
	ReturnType *TypeRefData           `json:"return_type"`
	Params     []*ParamDescriptorData `json:"params,omitempty"`
	Source     *SourceLocation        `json:"source,omitempty"`
}

// InterfaceDescriptorData is the JSON-serializable form of ast.Interface.
type InterfaceDescriptorData struct {
	Name       string                     `json:"name"`
	Operations []*OperationDescriptorData `json:"operations,omitempty"`
	Source     *SourceLocation            `json:"source,omitempty"`
}

// KeyDeclData is the JSON-serializable form of ast.KeyDecl.
type KeyDeclData struct {
	StructName string          `json:"struct_name"`
	Fields     []string        `json:"fields"`
	Source     *SourceLocation `json:"source,omitempty"`
}

// NamespaceDescriptorData is the JSON-serializable form of ast.Namespace.
type NamespaceDescriptorData struct {
	Name       string                     `json:"name"`
	Structs    []*StructDescriptorData    `json:"structs,omitempty"`
	Enums      []*EnumDescriptorData      `json:"enums,omitempty"`
	Consts     []*ConstDescriptorData     `json:"consts,omitempty"`
	Interfaces []*InterfaceDescriptorData `json:"interfaces,omitempty"`
	KeyDecls   []*KeyDeclData             `json:"key_decls,omitempty"`
	Source     *SourceLocation            `json:"source,omitempty"`
}

// FileDescriptorData mirrors google::protobuf::FileDescriptorProto.
type FileDescriptorData struct {
	Name         string                     `json:"name"`
	Dependencies []string                   `json:"dependencies,omitempty"`
	Namespaces   []*NamespaceDescriptorData `json:"namespaces,omitempty"`
	Source       *SourceLocation            `json:"source,omitempty"`
}

// FileDescriptorSet mirrors google::protobuf::FileDescriptorSet.
type FileDescriptorSet struct {
	FormatVersion string                `json:"format_version"`
	Files         []*FileDescriptorData `json:"file"`
}

// FileDescriptor is the linked runtime descriptor for one .tars file in a DescriptorPool.
type FileDescriptor struct {
	Name           string
	DiskPath       string
	descriptorPath string // CLI descriptor publisher, never serialized
	Document       *ast.Document
	Dependencies   []*FileDescriptor
	TransitiveDeps []*FileDescriptor
	IsPrimary      bool
}

// DescriptorPool mirrors google::protobuf::DescriptorPool, holding all loaded files
// in topological order along with global symbol tables across namespaces.
type DescriptorPool struct {
	Files         []*FileDescriptor
	filesByName   map[string]*FileDescriptor
	filesByKey    map[string]*FileDescriptor
	Structs       map[string]*ast.Struct
	Enums         map[string]*ast.Enum
	Consts        map[string]*ast.Const
	Interfaces    map[string]*ast.Interface
	structOwner   map[string]*FileDescriptor
	enumOwner     map[string]*FileDescriptor
	constOwner    map[string]*FileDescriptor
	ifaceOwner    map[string]*FileDescriptor
	visibleByFile map[*FileDescriptor]map[*FileDescriptor]bool
}

// NewDescriptorPool constructs an empty DescriptorPool.
func NewDescriptorPool() *DescriptorPool {
	return &DescriptorPool{
		filesByName:   make(map[string]*FileDescriptor),
		filesByKey:    make(map[string]*FileDescriptor),
		Structs:       make(map[string]*ast.Struct),
		Enums:         make(map[string]*ast.Enum),
		Consts:        make(map[string]*ast.Const),
		Interfaces:    make(map[string]*ast.Interface),
		structOwner:   make(map[string]*FileDescriptor),
		enumOwner:     make(map[string]*FileDescriptor),
		constOwner:    make(map[string]*FileDescriptor),
		ifaceOwner:    make(map[string]*FileDescriptor),
		visibleByFile: make(map[*FileDescriptor]map[*FileDescriptor]bool),
	}
}

// FindFile looks up a FileDescriptor by virtual/display name or canonical key.
func (p *DescriptorPool) FindFile(name string) *FileDescriptor {
	if fd, ok := p.filesByName[name]; ok {
		return fd
	}
	if fd, ok := p.filesByKey[normalizePoolKey(name)]; ok {
		return fd
	}
	return nil
}

// FindStruct looks up a struct by its scoped ID ("Ns::Name").
func (p *DescriptorPool) FindStruct(sid string) *ast.Struct {
	return p.Structs[sid]
}

// FindEnum looks up an enum by its scoped ID ("Ns::Name").
func (p *DescriptorPool) FindEnum(sid string) *ast.Enum {
	return p.Enums[sid]
}

// FindConst looks up a const by its scoped ID ("Ns::Name").
func (p *DescriptorPool) FindConst(sid string) *ast.Const {
	return p.Consts[sid]
}

// FindInterface looks up an interface by its scoped ID ("Ns::Name").
func (p *DescriptorPool) FindInterface(sid string) *ast.Interface {
	return p.Interfaces[sid]
}

// BuildFileDescriptorSet serializes either primary files or all files (+ transitive imports)
// into a FileDescriptorSet, optionally preserving source spans and doc comments.
func (p *DescriptorPool) BuildFileDescriptorSet(primaryFiles []*FileDescriptor, includeImports, includeSourceInfo bool) *FileDescriptorSet {
	included := make(map[*FileDescriptor]bool)
	var ordered []*FileDescriptor

	var addFile func(fd *FileDescriptor)
	addFile = func(fd *FileDescriptor) {
		if fd == nil || included[fd] {
			return
		}
		if includeImports {
			for _, dep := range fd.Dependencies {
				addFile(dep)
			}
		}
		included[fd] = true
		ordered = append(ordered, fd)
	}

	if len(primaryFiles) == 0 {
		for _, fd := range p.Files {
			addFile(fd)
		}
	} else {
		for _, fd := range primaryFiles {
			addFile(fd)
		}
	}

	set := &FileDescriptorSet{
		FormatVersion: DescriptorSetFormatVersion,
		Files:         make([]*FileDescriptorData, 0, len(ordered)),
	}
	for _, fd := range ordered {
		deps := make([]string, 0, len(fd.Document.Includes))
		if len(fd.Dependencies) > 0 {
			for _, dep := range fd.Dependencies {
				deps = append(deps, dep.Name)
			}
		} else {
			deps = append(deps, fd.Document.Includes...)
		}
		set.Files = append(set.Files, DocumentToDescriptorData(fd.Document, fd.Name, deps, includeSourceInfo))
	}
	return set
}

// MarshalDescriptorSetJSON encodes a FileDescriptorSet as indented JSON.
func MarshalDescriptorSetJSON(set *FileDescriptorSet) ([]byte, error) {
	if set == nil {
		return nil, i18n.Errorf("nil FileDescriptorSet", "FileDescriptorSet 为空")
	}
	if set.FormatVersion == "" {
		set.FormatVersion = DescriptorSetFormatVersion
	}
	return json.MarshalIndent(set, "", "  ")
}

// UnmarshalDescriptorSetJSON decodes a FileDescriptorSet from JSON bytes.
func UnmarshalDescriptorSetJSON(data []byte) (*FileDescriptorSet, error) {
	var set FileDescriptorSet
	if err := json.Unmarshal(data, &set); err != nil {
		return nil, i18n.Errorf("decode FileDescriptorSet: %w", "解码 FileDescriptorSet 失败: %w", err)
	}
	for _, f := range set.Files {
		if err := validateDescriptor(f); err != nil {
			return nil, err
		}
	}
	return &set, nil
}

// WriteDescriptorSetFile atomically writes a FileDescriptorSet JSON file to disk.
func WriteDescriptorSetFile(filePath string, set *FileDescriptorSet) error {
	data, err := MarshalDescriptorSetJSON(set)
	if err != nil {
		return err
	}
	return output.WriteFile(filePath, append(data, '\n'))
}

// ReadDescriptorSetFile reads and parses a FileDescriptorSet JSON file from disk.
func ReadDescriptorSetFile(filePath string) (*FileDescriptorSet, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, i18n.Errorf("read descriptor set %q: %w", "读取描述符集 %q 失败: %w", filePath, err)
	}
	return UnmarshalDescriptorSetJSON(data)
}

// Importer mirrors google::protobuf::compiler::Importer: it loads input files and their
// transitive #include graph from a SourceTree in strict topological order, detects cycles,
// populates IncludedNamespaces, and runs semantic linking + validation into a DescriptorPool.
type Importer struct {
	localDir  string
	priority  bool
	tree      parser.SourceTree
	collector parser.ErrorCollector
	ownColl   *parser.ListErrorCollector
}

// NewImporter constructs an Importer using tree and optional collector.
func NewImporter(tree parser.SourceTree, collector parser.ErrorCollector) *Importer {
	own := parser.NewListErrorCollector()
	if collector == nil {
		collector = own
	}
	return &Importer{
		tree:      tree,
		collector: collector,
		ownColl:   own,
	}
}

// Diagnostics returns diagnostics collected by this Importer.
func (im *Importer) Diagnostics() []parser.Diagnostic {
	if im.ownColl == nil {
		return nil
	}
	out := make([]parser.Diagnostic, len(im.ownColl.Diagnostics))
	copy(out, im.ownColl.Diagnostics)
	return out
}

// Warnings returns warning diagnostics collected by this Importer.
func (im *Importer) Warnings() []parser.Diagnostic {
	if im.ownColl == nil {
		return nil
	}
	return im.ownColl.Warnings()
}

// Import loads one or more primary files and all transitive #include dependencies,
// returning the linked DescriptorPool and the list of primary FileDescriptors.
func (im *Importer) Import(fileNames ...string) (*DescriptorPool, []*FileDescriptor, error) {
	pool := NewDescriptorPool()
	activeStack := make([]string, 0, 8)
	activeIndex := make(map[string]int)
	loadedByKey := make(map[string]*FileDescriptor)

	var loadFile func(requestedPath, parentDir, parentFile string, includeLine, includeCol int, isPrimary bool) (*FileDescriptor, error)
	loadFile = func(requestedPath, parentDir, parentFile string, includeLine, includeCol int, isPrimary bool) (*FileDescriptor, error) {
		if !parser.ValidSourcePath(requestedPath) {
			err := i18n.Errorf("invalid source path %q", "无效的源文件路径 %q", requestedPath)
			im.addError(parentFile, includeLine, includeCol, i18n.Of(im.collector).Error(err))
			return nil, err
		}
		cleanReq := strings.Trim(strings.TrimSpace(requestedPath), "\"")
		if cleanReq == "" {
			err := i18n.Errorf("empty file path", "文件路径为空")
			im.addError(parentFile, includeLine, includeCol, i18n.Of(im.collector).Error(err))
			return nil, err
		}

		content, resolvedPath, virtualName, err := im.OpenSource(cleanReq, parentDir)
		if err != nil {
			if parentFile != "" {
				im.addError(parentFile, includeLine, includeCol, fmt.Sprintf(i18n.Of(im.collector).Text("cannot resolve #include %q: %v", "无法解析 #include %q: %v"), cleanReq, err))
			} else {
				im.addError(cleanReq, 0, 0, fmt.Sprintf(i18n.Of(im.collector).Text("failed to read file %s: %v", "读取文件 %s 失败: %v"), cleanReq, err))
			}
			return nil, err
		}

		key := normalizePoolKey(resolvedPath)
		if key == "" {
			key = normalizePoolKey(virtualName)
		}

		// Cycle detection via active stack
		if idx, inStack := activeIndex[key]; inStack {
			chain := append(append([]string(nil), activeStack[idx:]...), virtualName)
			im.addError(parentFile, includeLine, includeCol,
				fmt.Sprintf(i18n.Of(im.collector).Text("circular #include detected: %s", "检测到循环包含: %s"), strings.Join(chain, " -> ")))
			return nil, i18n.Errorf("circular #include detected: %s", "检测到循环包含: %s", strings.Join(chain, " -> "))
		}

		// Already loaded earlier (diamond include or multiple CLI files)
		if existing, ok := loadedByKey[key]; ok {
			if isPrimary {
				existing.IsPrimary = true
			}
			return existing, nil
		}

		activeIndex[key] = len(activeStack)
		activeStack = append(activeStack, virtualName)
		defer func() {
			delete(activeIndex, key)
			activeStack = activeStack[:len(activeStack)-1]
		}()

		p := parser.NewParser(string(content), virtualName, nil)
		p.SetSkipIncludeLoads(true)
		p.SetErrorCollector(im.wrapCollector())
		doc, parseErr := p.ParseString(string(content))
		if doc == nil {
			if parseErr != nil {
				return nil, parseErr
			}
			return nil, i18n.Errorf("failed to parse %s", "解析 %s 失败", virtualName)
		}

		fd := &FileDescriptor{
			Name:      virtualName,
			DiskPath:  resolvedPath,
			Document:  doc,
			IsPrimary: isPrimary,
		}

		curDir := dirForSearch(virtualName, resolvedPath, im.tree)
		seenDep := make(map[*FileDescriptor]bool)
		seenTrans := make(map[*FileDescriptor]bool)
		seenIncNs := make(map[*ast.Namespace]bool)
		seenIncFile := make(map[string]bool)

		for i, incPath := range doc.Includes {
			var line, col int
			if i < len(doc.IncludeDecls) {
				line = doc.IncludeDecls[i].Span.StartLine
				col = doc.IncludeDecls[i].Span.StartCol
			}
			depFD, depErr := loadFile(incPath, curDir, virtualName, line, col, false)
			if depErr != nil || depFD == nil {
				continue
			}
			if _, disk := im.tree.(*parser.DiskSourceTree); disk && !filepath.IsAbs(incPath) {
				sibling := filepath.Join(curDir, incPath)
				if sibling != depFD.DiskPath {
					if info, err := os.Stat(sibling); err == nil && !info.IsDir() {
						im.wrapCollector().AddWarning(virtualName, line, col, fmt.Sprintf(i18n.Of(im.collector).Text("include %q resolves to %s, shadowing %s", "包含文件 %q 解析为 %s，遮蔽了 %s"), incPath, depFD.DiskPath, sibling))
					}
				}
			}
			if i < len(doc.IncludeDecls) {
				doc.IncludeDecls[i].ResolvedPath = depFD.DiskPath
			}
			if !seenDep[depFD] {
				seenDep[depFD] = true
				fd.Dependencies = append(fd.Dependencies, depFD)
			}
			// Merge transitive deps in topological order
			for _, td := range depFD.TransitiveDeps {
				if !seenTrans[td] {
					seenTrans[td] = true
					fd.TransitiveDeps = append(fd.TransitiveDeps, td)
				}
			}
			if !seenTrans[depFD] {
				seenTrans[depFD] = true
				fd.TransitiveDeps = append(fd.TransitiveDeps, depFD)
			}
		}

		// Populate Document.IncludedNamespaces and Document.IncludedFiles in topological order
		for _, dep := range fd.TransitiveDeps {
			incPath := dep.DiskPath
			if incPath == "" {
				incPath = dep.Name
			}
			if !seenIncFile[incPath] {
				seenIncFile[incPath] = true
				doc.IncludedFiles = append(doc.IncludedFiles, incPath)
			}
			for _, ns := range dep.Document.Namespaces {
				if !seenIncNs[ns] {
					seenIncNs[ns] = true
					doc.IncludedNamespaces = append(doc.IncludedNamespaces, ns)
				}
			}
		}

		loadedByKey[key] = fd
		pool.registerFile(fd, key)
		return fd, nil
	}

	var primaries []*FileDescriptor
	for _, fn := range fileNames {
		fd, _ := loadFile(fn, "", "", 0, 0, true)
		if fd != nil {
			primaries = append(primaries, fd)
		}
	}

	if _, disk := im.tree.(*parser.DiskSourceTree); disk {
		if err := pool.uniqueNames(); err != nil {
			return pool, primaries, err
		}
	}
	// Run semantic linking & validation even if some files had warnings,
	// skipping sema only if parsing failed to produce any valid file.
	if len(pool.Files) > 0 && !im.ownColl.HasErrors() {
		pool.LinkAndValidate(im.wrapCollector())
	}

	if im.ownColl.HasErrors() {
		return pool, primaries, im.ownColl.Err()
	}
	return pool, primaries, nil
}

// LoadFromDescriptorSet reconstructs a linked DescriptorPool from a serialized FileDescriptorSet.
func LoadFromDescriptorSet(set *FileDescriptorSet, collector parser.ErrorCollector) (*DescriptorPool, []*FileDescriptor, error) {
	own := parser.NewListErrorCollector()
	if collector == nil {
		collector = own
	}
	wrap := &teeCollector{primary: collector, mirror: own}

	pool := NewDescriptorPool()
	if set == nil {
		return pool, nil, i18n.Errorf("nil FileDescriptorSet", "FileDescriptorSet 为空")
	}

	byName := make(map[string]*FileDescriptor, len(set.Files))
	var fds []*FileDescriptor
	for _, fdata := range set.Files {
		if err := validateDescriptor(fdata); err != nil {
			return pool, nil, err
		}
		if byName[fdata.Name] != nil {
			return pool, nil, i18n.Errorf("duplicate descriptor name %q", "重复的描述符名称 %q", fdata.Name)
		}
		doc := descriptorDocument(fdata)
		fd := &FileDescriptor{
			Name:      fdata.Name,
			DiskPath:  fdata.Name,
			Document:  doc,
			IsPrimary: true,
		}
		byName[fdata.Name] = fd
		fds = append(fds, fd)
	}

	// Wire dependencies and topological ordering via DFS.
	visited := make(map[*FileDescriptor]int) // 0=unvisited, 1=visiting, 2=done
	var topoOrder []*FileDescriptor
	var visit func(fd *FileDescriptor, stack []string) error
	visit = func(fd *FileDescriptor, stack []string) error {
		if visited[fd] == 2 {
			return nil
		}
		if visited[fd] == 1 {
			chain := append(append([]string(nil), stack...), fd.Name)
			wrap.AddError(fd.Name, 0, 0, fmt.Sprintf(i18n.Of(wrap).Text("circular dependency in FileDescriptorSet: %s", "FileDescriptorSet 中存在循环依赖: %s"), strings.Join(chain, " -> ")))
			return i18n.Errorf("circular dependency in FileDescriptorSet: %s", "FileDescriptorSet 存在循环依赖: %s", strings.Join(chain, " -> "))
		}
		visited[fd] = 1
		seenTrans := make(map[*FileDescriptor]bool)
		seenIncNs := make(map[*ast.Namespace]bool)
		for _, depName := range fd.Document.Includes {
			dep, err := descriptorByName(byName, depName)
			if err != nil {
				return i18n.Errorf("ambiguous dependency %q in %s; specify the full virtual path", "依赖 %q 在 %s 中存在歧义，请指定完整虚拟路径", depName, fd.Name)
			}
			if dep == nil {
				return i18n.Errorf("missing dependency %q in %s; supply the dependency or export with --include_imports", "缺少依赖 %q（%s），请提供依赖或导出时使用 --include_imports", depName, fd.Name)
			}
			if err := visit(dep, append(stack, fd.Name)); err != nil {
				return err
			}
			fd.Dependencies = append(fd.Dependencies, dep)
			for _, td := range dep.TransitiveDeps {
				if !seenTrans[td] {
					seenTrans[td] = true
					fd.TransitiveDeps = append(fd.TransitiveDeps, td)
				}
			}
			if !seenTrans[dep] {
				seenTrans[dep] = true
				fd.TransitiveDeps = append(fd.TransitiveDeps, dep)
			}
		}
		for _, dep := range fd.TransitiveDeps {
			fd.Document.IncludedFiles = append(fd.Document.IncludedFiles, dep.Name)
			for _, ns := range dep.Document.Namespaces {
				if !seenIncNs[ns] {
					seenIncNs[ns] = true
					fd.Document.IncludedNamespaces = append(fd.Document.IncludedNamespaces, ns)
				}
			}
		}
		visited[fd] = 2
		topoOrder = append(topoOrder, fd)
		return nil
	}

	for _, fd := range fds {
		if err := visit(fd, nil); err != nil {
			return pool, fds, err
		}
	}
	for _, fd := range topoOrder {
		pool.registerFile(fd, normalizePoolKey(fd.Name))
	}

	if !own.HasErrors() {
		pool.LinkAndValidate(wrap)
	}
	if own.HasErrors() {
		return pool, fds, own.Err()
	}
	return pool, fds, nil
}

// BuildPoolFromDocuments creates and validates a DescriptorPool from already-parsed AST documents.
func BuildPoolFromDocuments(docs []*ast.Document, collector parser.ErrorCollector) (*DescriptorPool, error) {
	own := parser.NewListErrorCollector()
	if collector == nil {
		collector = own
	}
	wrap := &teeCollector{primary: collector, mirror: own}

	pool := NewDescriptorPool()
	for i, doc := range docs {
		if doc == nil {
			continue
		}
		name := doc.FileName
		if name == "" {
			name = fmt.Sprintf("doc_%d.tars", i)
		}
		fd := &FileDescriptor{
			Name:      name,
			DiskPath:  name,
			Document:  doc,
			IsPrimary: true,
		}
		pool.registerFile(fd, normalizePoolKey(name))
	}
	pool.LinkAndValidate(wrap)
	if own.HasErrors() {
		return pool, own.Err()
	}
	return pool, nil
}

func (p *DescriptorPool) registerFile(fd *FileDescriptor, key string) {
	p.Files = append(p.Files, fd)
	p.filesByName[fd.Name] = fd
	if key != "" {
		p.filesByKey[key] = fd
	}
	vis := make(map[*FileDescriptor]bool, len(fd.TransitiveDeps)+1)
	vis[fd] = true
	for _, dep := range fd.TransitiveDeps {
		vis[dep] = true
	}
	p.visibleByFile[fd] = vis
}

// OpenSource resolves a file using the same search rules for IDL compilation
// and text-preserving tools such as merge. Pass an empty parentDir for roots.
func (im *Importer) OpenSource(reqPath, parentDir string) (content []byte, resolvedPath, virtualName string, err error) {
	if !parser.ValidSourcePath(reqPath) || !parser.ValidSourcePath(parentDir) {
		return nil, "", "", i18n.Errorf("invalid source path %q", "无效的源文件路径 %q", reqPath)
	}
	if im.localDir != "" && parentDir != "" {
		full := reqPath
		if !filepath.IsAbs(full) {
			full = filepath.Join(im.localDir, reqPath)
		}
		short := filepath.Join(im.localDir, filepath.Base(reqPath))
		if im.priority {
			full, short = short, full
		}
		for _, candidate := range []string{full, short} {
			if st, e := os.Stat(candidate); e == nil && !st.IsDir() {
				abs, e := filepath.Abs(candidate)
				if e != nil {
					return nil, "", "", e
				}
				data, e := os.ReadFile(abs)
				return data, abs, im.virtualNameFor(candidate, abs), e
			}
		}
	}
	// An explicit disk input must not be shadowed by an include mapping.
	if _, disk := im.tree.(*parser.DiskSourceTree); disk && parentDir == "" {
		if _, statErr := os.Stat(reqPath); statErr == nil || !os.IsNotExist(statErr) {
			abs, err := filepath.Abs(reqPath)
			if err != nil {
				return nil, "", "", err
			}
			data, err := os.ReadFile(abs)
			return data, abs, im.virtualNameFor(reqPath, abs), err
		}
	}
	if im.tree != nil {
		if data, res, openErr := im.tree.Open(reqPath); openErr == nil {
			return data, res, im.virtualNameFor(reqPath, res), nil
		}
		if parentDir != "" && parentDir != "." {
			// Try slash-joined relative path against SourceTree (works for MemorySourceTree and DiskSourceTree)
			relVirtual := path.Join(strings.ReplaceAll(parentDir, "\\", "/"), reqPath)
			if data, res, openErr := im.tree.Open(relVirtual); openErr == nil {
				return data, res, im.virtualNameFor(relVirtual, res), nil
			}
			// Also try OS filesystem relative to parent disk dir when using DiskSourceTree
			if _, isDisk := im.tree.(*parser.DiskSourceTree); isDisk {
				diskCand := filepath.Join(parentDir, reqPath)
				if info, stErr := os.Stat(diskCand); stErr == nil && !info.IsDir() {
					abs, absErr := filepath.Abs(diskCand)
					if absErr != nil {
						abs = filepath.Clean(diskCand)
					}
					if data, readErr := os.ReadFile(abs); readErr == nil {
						return data, abs, im.virtualNameFor(reqPath, abs), nil
					}
				}
			}
		}
		return nil, "", "", fmt.Errorf("%w: %s", parser.ErrFileNotFound, reqPath)
	}

	// Fallback to plain OS filesystem
	candidates := []string{reqPath}
	if parentDir != "" && parentDir != "." {
		candidates = append([]string{filepath.Join(parentDir, reqPath)}, candidates...)
	}
	for _, cand := range candidates {
		if info, stErr := os.Stat(cand); stErr == nil && !info.IsDir() {
			abs, absErr := filepath.Abs(cand)
			if absErr != nil {
				abs = filepath.Clean(cand)
			}
			data, readErr := os.ReadFile(abs)
			if readErr != nil {
				return nil, "", "", readErr
			}
			return data, abs, reqPath, nil
		}
	}
	return nil, "", "", fmt.Errorf("%w: %s", parser.ErrFileNotFound, reqPath)
}

func (im *Importer) virtualNameFor(reqPath, resolvedPath string) string {
	if dst, ok := im.tree.(*parser.DiskSourceTree); ok && resolvedPath != "" {
		if vp, _, found := dst.DiskFileToVirtualFile(resolvedPath); found && vp != "" {
			return vp
		}
		// Unmapped sibling imports may arrive as absolute disk paths.
		// uniqueNames expands duplicate basenames to distinct suffixes.
		if filepath.IsAbs(reqPath) || strings.HasPrefix(filepath.ToSlash(filepath.Clean(reqPath)), "../") {
			return filepath.Base(resolvedPath)
		}
	}
	return strings.TrimPrefix(path.Clean(strings.ReplaceAll(reqPath, "\\", "/")), "./")
}

func dirForSearch(virtualName, resolvedPath string, tree parser.SourceTree) string {
	if _, isMem := tree.(*parser.MemorySourceTree); isMem {
		return path.Dir(strings.ReplaceAll(virtualName, "\\", "/"))
	}
	if resolvedPath != "" {
		return filepath.Dir(resolvedPath)
	}
	return filepath.Dir(virtualName)
}

func normalizePoolKey(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if _, err := os.Stat(p); err == nil {
		if abs, absErr := filepath.Abs(p); absErr == nil {
			return filepath.Clean(abs)
		}
	}
	return strings.TrimPrefix(path.Clean(strings.ReplaceAll(p, "\\", "/")), "./")
}

type teeCollector struct {
	primary parser.ErrorCollector
	mirror  *parser.ListErrorCollector
}

func (t *teeCollector) Language() i18n.Language { return i18n.Of(t.primary) }

func (t *teeCollector) AddError(file string, line, col int, msg string) {
	if t.primary != nil {
		t.primary.AddError(file, line, col, msg)
	}
	if t.mirror != nil && t.primary != t.mirror {
		t.mirror.AddError(file, line, col, msg)
	}
}

func (t *teeCollector) AddWarning(file string, line, col int, msg string) {
	if t.primary != nil {
		t.primary.AddWarning(file, line, col, msg)
	}
	if t.mirror != nil && t.primary != t.mirror {
		t.mirror.AddWarning(file, line, col, msg)
	}
}

func (im *Importer) wrapCollector() parser.ErrorCollector {
	return &teeCollector{primary: im.collector, mirror: im.ownColl}
}

func (im *Importer) addError(file string, line, col int, msg string) {
	im.wrapCollector().AddError(file, line, col, msg)
}

// --- AST <-> FileDescriptorData conversion ---

// DocumentToDescriptorData converts an *ast.Document into a serializable FileDescriptorData.
func DocumentToDescriptorData(doc *ast.Document, name string, deps []string, includeSourceInfo bool) *FileDescriptorData {
	if name == "" {
		name = doc.FileName
	}
	location := func(span ast.SourceSpan, leading, trailing string) *SourceLocation {
		if !includeSourceInfo {
			return nil
		}
		if !span.IsValid() && leading == "" && trailing == "" {
			return nil
		}
		// Use the final logical name after disambiguating duplicate basenames.
		span.File = name
		return &SourceLocation{
			Span:             span,
			LeadingComments:  leading,
			TrailingComments: trailing,
		}
	}
	fd := &FileDescriptorData{
		Name:         name,
		Dependencies: append([]string(nil), deps...),
		Source:       location(doc.Span, doc.LeadingComments, ""),
	}
	for _, ns := range doc.Namespaces {
		nsData := &NamespaceDescriptorData{
			Name:   ns.Name,
			Source: location(ns.Span, ns.LeadingComments, ns.TrailingComments),
		}
		for _, c := range ns.Consts {
			nsData.Consts = append(nsData.Consts, &ConstDescriptorData{
				Type:   typeToRefData(c.Type),
				Name:   c.Name,
				Value:  c.Value,
				Source: location(c.Span, c.LeadingComments, c.TrailingComments),
			})
		}
		for _, e := range ns.Enums {
			ed := &EnumDescriptorData{
				Name:   e.Name,
				SID:    e.SID,
				Source: location(e.Span, e.LeadingComments, e.TrailingComments),
			}
			for _, m := range e.Members {
				ed.Members = append(ed.Members, &EnumMemberDescriptorData{
					Name:     m.Name,
					HasValue: m.HasValue,
					Value:    m.Value,
					Source:   location(m.Span, m.LeadingComments, m.TrailingComments),
				})
			}
			nsData.Enums = append(nsData.Enums, ed)
		}
		for _, s := range ns.Structs {
			sd := &StructDescriptorData{
				Name:   s.Name,
				SID:    s.SID,
				Keys:   append([]string(nil), s.Keys...),
				Source: location(s.Span, s.LeadingComments, s.TrailingComments),
			}
			for _, f := range s.Fields {
				sd.Fields = append(sd.Fields, &FieldDescriptorData{
					Tag:          f.Tag,
					IsRequired:   f.IsRequired,
					Type:         typeToRefData(f.Type),
					Name:         f.Name,
					HasDefault:   f.HasDefault,
					DefaultValue: f.DefaultValue,
					Source:       location(f.Span, f.LeadingComments, f.TrailingComments),
				})
			}
			nsData.Structs = append(nsData.Structs, sd)
		}
		for _, iface := range ns.Interfaces {
			id := &InterfaceDescriptorData{
				Name:   iface.Name,
				Source: location(iface.Span, iface.LeadingComments, iface.TrailingComments),
			}
			for _, op := range iface.Operations {
				od := &OperationDescriptorData{
					Name:       op.Name,
					ReturnType: typeToRefData(op.ReturnType),
					Source:     location(op.Span, op.LeadingComments, op.TrailingComments),
				}
				for _, p := range op.Params {
					od.Params = append(od.Params, &ParamDescriptorData{
						Type:       typeToRefData(p.Type),
						Name:       p.Name,
						IsOut:      p.IsOut,
						IsRouteKey: p.IsRouteKey,
						Source:     location(p.Span, p.LeadingComments, p.TrailingComments),
					})
				}
				id.Operations = append(id.Operations, od)
			}
			nsData.Interfaces = append(nsData.Interfaces, id)
		}
		for _, kd := range ns.KeyDecls {
			nsData.KeyDecls = append(nsData.KeyDecls, &KeyDeclData{
				StructName: kd.StructName,
				Fields:     append([]string(nil), kd.Fields...),
				Source:     location(kd.Span, kd.LeadingComments, kd.TrailingComments),
			})
		}
		fd.Namespaces = append(fd.Namespaces, nsData)
	}
	return fd
}

// DescriptorDataToDocument reconstructs an *ast.Document from a FileDescriptorData.
// It returns nil for descriptors that cannot be safely converted.
func DescriptorDataToDocument(fd *FileDescriptorData) *ast.Document {
	if validateDescriptor(fd) != nil {
		return nil
	}
	return descriptorDocument(fd)
}

func descriptorDocument(fd *FileDescriptorData) *ast.Document {
	doc := &ast.Document{
		FileName: fd.Name,
		Includes: append([]string(nil), fd.Dependencies...),
	}
	if fd.Source != nil {
		doc.Span = fd.Source.Span
		doc.LeadingComments = fd.Source.LeadingComments
	}
	for _, nsData := range fd.Namespaces {
		ns := &ast.Namespace{
			Name: nsData.Name,
		}
		if nsData.Source != nil {
			ns.Span = nsData.Source.Span
			ns.LeadingComments = nsData.Source.LeadingComments
			ns.TrailingComments = nsData.Source.TrailingComments
		}
		for _, c := range nsData.Consts {
			ac := &ast.Const{
				Type:  refDataToType(c.Type),
				Name:  c.Name,
				Value: c.Value,
			}
			if c.Source != nil {
				ac.Span = c.Source.Span
				ac.LeadingComments = c.Source.LeadingComments
				ac.TrailingComments = c.Source.TrailingComments
			}
			ns.Consts = append(ns.Consts, ac)
		}
		for _, e := range nsData.Enums {
			ae := &ast.Enum{
				Name: e.Name,
				SID:  e.SID,
			}
			if ae.SID == "" {
				ae.SID = ns.Name + "::" + e.Name
			}
			if e.Source != nil {
				ae.Span = e.Source.Span
				ae.LeadingComments = e.Source.LeadingComments
				ae.TrailingComments = e.Source.TrailingComments
			}
			for _, m := range e.Members {
				am := &ast.EnumMember{
					Name:     m.Name,
					HasValue: m.HasValue,
					Value:    m.Value,
				}
				if m.Source != nil {
					am.Span = m.Source.Span
					am.LeadingComments = m.Source.LeadingComments
					am.TrailingComments = m.Source.TrailingComments
				}
				ae.Members = append(ae.Members, am)
			}
			ns.Enums = append(ns.Enums, ae)
		}
		for _, s := range nsData.Structs {
			as := &ast.Struct{
				Name: s.Name,
				SID:  s.SID,
				Keys: append([]string(nil), s.Keys...),
			}
			if as.SID == "" {
				as.SID = ns.Name + "::" + s.Name
			}
			if s.Source != nil {
				as.Span = s.Source.Span
				as.LeadingComments = s.Source.LeadingComments
				as.TrailingComments = s.Source.TrailingComments
			}
			for _, f := range s.Fields {
				af := &ast.Field{
					Tag:          f.Tag,
					IsRequired:   f.IsRequired,
					Type:         refDataToType(f.Type),
					Name:         f.Name,
					HasDefault:   f.HasDefault,
					DefaultValue: f.DefaultValue,
				}
				if f.Source != nil {
					af.Span = f.Source.Span
					af.LeadingComments = f.Source.LeadingComments
					af.TrailingComments = f.Source.TrailingComments
				}
				as.Fields = append(as.Fields, af)
			}
			ns.Structs = append(ns.Structs, as)
		}
		for _, iface := range nsData.Interfaces {
			ai := &ast.Interface{
				Name: iface.Name,
			}
			if iface.Source != nil {
				ai.Span = iface.Source.Span
				ai.LeadingComments = iface.Source.LeadingComments
				ai.TrailingComments = iface.Source.TrailingComments
			}
			for _, op := range iface.Operations {
				ao := &ast.Operation{
					Name:       op.Name,
					ReturnType: refDataToType(op.ReturnType),
				}
				if op.Source != nil {
					ao.Span = op.Source.Span
					ao.LeadingComments = op.Source.LeadingComments
					ao.TrailingComments = op.Source.TrailingComments
				}
				for _, p := range op.Params {
					ap := &ast.ParamDecl{
						Type:       refDataToType(p.Type),
						Name:       p.Name,
						IsOut:      p.IsOut,
						IsRouteKey: p.IsRouteKey,
					}
					if p.Source != nil {
						ap.Span = p.Source.Span
						ap.LeadingComments = p.Source.LeadingComments
						ap.TrailingComments = p.Source.TrailingComments
					}
					ao.Params = append(ao.Params, ap)
				}
				ai.Operations = append(ai.Operations, ao)
			}
			ns.Interfaces = append(ns.Interfaces, ai)
		}
		for _, kd := range nsData.KeyDecls {
			ak := &ast.KeyDecl{
				StructName: kd.StructName,
				Fields:     append([]string(nil), kd.Fields...),
			}
			if kd.Source != nil {
				ak.Span = kd.Source.Span
				ak.LeadingComments = kd.Source.LeadingComments
				ak.TrailingComments = kd.Source.TrailingComments
			}
			ns.KeyDecls = append(ns.KeyDecls, ak)
		}
		doc.Namespaces = append(doc.Namespaces, ns)
	}
	return doc
}

func typeToRefData(t ast.Type) *TypeRefData {
	if t == nil {
		return nil
	}
	switch v := t.(type) {
	case *ast.BuiltinType:
		return &TypeRefData{
			Kind:       "builtin",
			Builtin:    builtinKindToName(v.Kind),
			IsUnsigned: v.IsUnsigned,
		}
	case *ast.VectorType:
		return &TypeRefData{
			Kind:        "vector",
			ElementType: typeToRefData(v.ElementType),
			ArraySize:   v.ArraySize,
			IsArray:     v.IsArray,
		}
	case *ast.MapType:
		return &TypeRefData{
			Kind:      "map",
			KeyType:   typeToRefData(v.KeyType),
			ValueType: typeToRefData(v.ValueType),
		}
	case *ast.CustomType:
		rk := ""
		if v.ResolvedKind != ast.ResolvedUnknown {
			rk = v.ResolvedKind.String()
		}
		return &TypeRefData{
			Kind:            "custom",
			CustomName:      v.Name,
			CustomNamespace: v.Namespace,
			CustomTypeName:  v.TypeName_,
			ResolvedKind:    rk,
			ResolvedSID:     v.ResolvedSID,
		}
	default:
		return nil
	}
}

func refDataToType(r *TypeRefData) ast.Type {
	if r == nil {
		return nil
	}
	switch r.Kind {
	case "builtin":
		return &ast.BuiltinType{
			Kind:       nameToBuiltinKind(r.Builtin),
			IsUnsigned: r.IsUnsigned,
		}
	case "vector":
		return &ast.VectorType{
			ElementType: refDataToType(r.ElementType),
			ArraySize:   r.ArraySize,
			IsArray:     r.IsArray,
		}
	case "map":
		return &ast.MapType{
			KeyType:   refDataToType(r.KeyType),
			ValueType: refDataToType(r.ValueType),
		}
	case "custom":
		var rk ast.ResolvedKind
		switch r.ResolvedKind {
		case "struct":
			rk = ast.ResolvedStruct
		case "enum":
			rk = ast.ResolvedEnum
		}
		return &ast.CustomType{
			Name:         r.CustomName,
			Namespace:    r.CustomNamespace,
			TypeName_:    r.CustomTypeName,
			ResolvedKind: rk,
			ResolvedSID:  r.ResolvedSID,
		}
	default:
		return &ast.BuiltinType{Kind: ast.KindVoid}
	}
}

func builtinKindToName(k ast.BuiltinKind) string {
	switch k {
	case ast.KindVoid:
		return "void"
	case ast.KindBool:
		return "bool"
	case ast.KindByte:
		return "byte"
	case ast.KindShort:
		return "short"
	case ast.KindInt:
		return "int"
	case ast.KindLong:
		return "long"
	case ast.KindFloat:
		return "float"
	case ast.KindDouble:
		return "double"
	case ast.KindString:
		return "string"
	default:
		return "void"
	}
}

func nameToBuiltinKind(name string) ast.BuiltinKind {
	switch name {
	case "bool":
		return ast.KindBool
	case "byte":
		return ast.KindByte
	case "short":
		return ast.KindShort
	case "int":
		return ast.KindInt
	case "long":
		return ast.KindLong
	case "float":
		return ast.KindFloat
	case "double":
		return ast.KindDouble
	case "string":
		return ast.KindString
	default:
		return ast.KindVoid
	}
}

// Implicit roots can assign the same virtual name to distinct inputs. Expand
// just those names to unique relative suffixes before linking or exporting.
func (p *DescriptorPool) uniqueNames() error {
	counts := map[string]int{}
	for _, fd := range p.Files {
		counts[fd.Name]++
	}
	for depth := 2; len(counts) < len(p.Files); depth++ {
		next := map[string]int{}
		for _, fd := range p.Files {
			if counts[fd.Name] > 1 {
				parts := strings.Split(filepath.ToSlash(filepath.Clean(fd.DiskPath)), "/")
				if len(parts) < depth || parts[len(parts)-depth] == "" {
					return i18n.Errorf("ambiguous descriptor %q; specify distinct -I mappings", "描述符 %q 存在歧义，请指定不同的 -I 映射", fd.Name)
				}
				fd.Name = strings.Join(parts[len(parts)-depth:], "/")
			}
			next[fd.Name]++
		}
		counts = next
	}
	p.filesByName = make(map[string]*FileDescriptor, len(p.Files))
	for _, fd := range p.Files {
		p.filesByName[fd.Name] = fd
	}
	return nil
}

// Short names are a convenience only for callers that did not specify a directory.
func descriptorByName(files map[string]*FileDescriptor, name string) (*FileDescriptor, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if fd := files[name]; fd != nil || strings.Contains(name, "/") {
		return fd, nil
	}
	var found *FileDescriptor
	for key, fd := range files {
		if path.Base(key) != name {
			continue
		}
		if found != nil {
			return nil, i18n.Errorf("ambiguous name %q", "名称 %q 存在歧义", name)
		}
		found = fd
	}
	return found, nil
}

// Compare the wire definitions without mutating the first publisher's source info.
func protocolDefinition(f *FileDescriptorData) *FileDescriptorData {
	return DocumentToDescriptorData(descriptorDocument(f), f.Name, f.Dependencies, false)
}
