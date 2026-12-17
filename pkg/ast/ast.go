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

// Package ast defines the Abstract Syntax Tree for Tars IDL
package ast

import "sort"

// SourceSpan records the source file and 1-based line/column range of an AST node.
type SourceSpan struct {
	File      string `json:"file,omitempty"`
	StartLine int    `json:"start_line,omitempty"`
	StartCol  int    `json:"start_col,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
	EndCol    int    `json:"end_col,omitempty"`
}

// IsValid reports whether the span holds a populated source position.
func (s SourceSpan) IsValid() bool {
	return s.StartLine > 0
}

// IncludeDecl records an #include directive along with its source span and resolved path.
type IncludeDecl struct {
	Path             string     `json:"path"`
	ResolvedPath     string     `json:"resolved_path,omitempty"`
	Span             SourceSpan `json:"span,omitempty"`
	LeadingComments  string     `json:"leading_comments,omitempty"`
	TrailingComments string     `json:"trailing_comments,omitempty"`
}

// KeyDecl records a key[StructName, field1, field2]; declaration in a namespace.
type KeyDecl struct {
	StructName       string     `json:"struct_name"`
	Fields           []string   `json:"fields"`
	Span             SourceSpan `json:"span,omitempty"`
	LeadingComments  string     `json:"leading_comments,omitempty"`
	TrailingComments string     `json:"trailing_comments,omitempty"`
}

// Document represents a complete Tars IDL file
type Document struct {
	FileName           string
	Includes           []string
	IncludeDecls       []*IncludeDecl
	IncludedFiles      []string
	Namespaces         []*Namespace
	IncludedNamespaces []*Namespace
	Span               SourceSpan
	LeadingComments    string
}

// Namespace represents a namespace in Tars IDL
type Namespace struct {
	Name             string
	Structs          []*Struct
	Enums            []*Enum
	Consts           []*Const
	Interfaces       []*Interface
	KeyDecls         []*KeyDecl
	Span             SourceSpan
	LeadingComments  string
	TrailingComments string
}

// BuiltinKind represents the kind of builtin type
type BuiltinKind int

const (
	KindVoid BuiltinKind = iota
	KindBool
	KindByte
	KindShort
	KindInt
	KindLong
	KindFloat
	KindDouble
	KindString
)

// Type represents a type in Tars IDL
type Type interface {
	TypeName() string
	IsSimple() bool
}

// BuiltinType represents a builtin type
type BuiltinType struct {
	Kind       BuiltinKind
	IsUnsigned bool
}

func (b *BuiltinType) TypeName() string {
	names := []string{"void", "bool", "byte", "short", "int", "long", "float", "double", "string"}
	if b.Kind >= 0 && int(b.Kind) < len(names) {
		prefix := ""
		if b.IsUnsigned {
			prefix = "unsigned "
		}
		return prefix + names[b.Kind]
	}
	return "unknown"
}

func (b *BuiltinType) IsSimple() bool {
	return b.Kind != KindVoid
}

// VectorType represents a vector<T> type
type VectorType struct {
	ElementType Type
	ArraySize   int  // 0 means not fixed-size array
	IsArray     bool // true if it's a fixed-size array
}

func (v *VectorType) TypeName() string {
	return "vector<" + v.ElementType.TypeName() + ">"
}

func (v *VectorType) IsSimple() bool {
	return false
}

// MapType represents a map<K, V> type
type MapType struct {
	KeyType   Type
	ValueType Type
}

func (m *MapType) TypeName() string {
	return "map<" + m.KeyType.TypeName() + ", " + m.ValueType.TypeName() + ">"
}

func (m *MapType) IsSimple() bool {
	return false
}

// ResolvedKind identifies the resolved concrete target of a CustomType.
type ResolvedKind int

const (
	ResolvedUnknown ResolvedKind = iota
	ResolvedStruct
	ResolvedEnum
)

func (k ResolvedKind) String() string {
	switch k {
	case ResolvedStruct:
		return "struct"
	case ResolvedEnum:
		return "enum"
	default:
		return "unknown"
	}
}

// CustomType represents a user-defined type (struct or enum)
type CustomType struct {
	Name           string       // Full name including namespace (e.g., "Namespace::TypeName")
	Namespace      string       // Namespace part
	TypeName_      string       // Just the type name
	Span           SourceSpan   `json:"span,omitempty"`
	ResolvedKind   ResolvedKind `json:"resolved_kind,omitempty"`
	ResolvedSID    string       `json:"resolved_sid,omitempty"`
	ResolvedStruct *Struct      `json:"-"`
	ResolvedEnum   *Enum        `json:"-"`
}

func (c *CustomType) TypeName() string {
	return c.Name
}

func (c *CustomType) IsSimple() bool {
	return c.ResolvedKind == ResolvedEnum
}

// Field represents a field in a struct
type Field struct {
	Tag              int
	IsRequired       bool
	Type             Type
	Name             string
	HasDefault       bool
	DefaultValue     string
	Span             SourceSpan
	LeadingComments  string
	TrailingComments string
}

// Struct represents a struct definition
type Struct struct {
	Name             string
	Fields           []*Field
	Keys             []string // For hash key definition
	SID              string   // Full scoped ID including namespace
	Span             SourceSpan
	LeadingComments  string
	TrailingComments string
}

// EnumMember represents a member of an enum
type EnumMember struct {
	Name             string
	HasValue         bool
	Value            int64
	Span             SourceSpan
	LeadingComments  string
	TrailingComments string
}

// Enum represents an enum definition
type Enum struct {
	Name             string
	Members          []*EnumMember
	SID              string // Full scoped ID including namespace
	Span             SourceSpan
	LeadingComments  string
	TrailingComments string
}

// Const represents a constant definition
type Const struct {
	Type             Type
	Name             string
	Value            string
	Span             SourceSpan
	LeadingComments  string
	TrailingComments string
}

// ParamDecl represents a parameter in a function
type ParamDecl struct {
	Type             Type
	Name             string
	IsOut            bool
	IsRouteKey       bool
	Span             SourceSpan
	LeadingComments  string
	TrailingComments string
}

// Operation represents a function/method in an interface
type Operation struct {
	Name             string
	ReturnType       Type
	Params           []*ParamDecl
	Span             SourceSpan
	LeadingComments  string
	TrailingComments string
}

// Interface represents an interface definition
type Interface struct {
	Name             string
	Operations       []*Operation
	Span             SourceSpan
	LeadingComments  string
	TrailingComments string
}

// UnsignedBits returns the original IDL width before parser promotion.
func (b *BuiltinType) UnsignedBits() int {
	if !b.IsUnsigned {
		return 0
	}
	switch b.Kind {
	case KindByte, KindShort:
		return 8
	case KindInt:
		return 16
	case KindLong:
		return 32
	}
	return 0
}

// WireFields returns the ordered view needed by forward-only binary readers.
// The original slice controls public constructors and source reflection.
func (s *Struct) WireFields() []*Field {
	fields := append([]*Field(nil), s.Fields...)
	sort.SliceStable(fields, func(i, j int) bool { return fields[i].Tag < fields[j].Tag })
	return fields
}

// MergedNamespaces groups repeated module blocks within one source for
// backends that emit one file per module. Keep the parsed blocks intact for
// source diagnostics and descriptor export.
func (d *Document) MergedNamespaces() []*Namespace {
	var result []*Namespace
	byName := make(map[string]*Namespace)
	for _, ns := range d.Namespaces {
		dst := byName[ns.Name]
		if dst == nil {
			dst = &Namespace{Name: ns.Name, Span: ns.Span}
			byName[ns.Name] = dst
			result = append(result, dst)
		}
		dst.LeadingComments += ns.LeadingComments
		dst.TrailingComments += ns.TrailingComments
		dst.Consts = append(dst.Consts, ns.Consts...)
		dst.Enums = append(dst.Enums, ns.Enums...)
		dst.Structs = append(dst.Structs, ns.Structs...)
		dst.Interfaces = append(dst.Interfaces, ns.Interfaces...)
		dst.KeyDecls = append(dst.KeyDecls, ns.KeyDecls...)
	}
	return result
}

// EnumsFirst separates enum declarations from their consumers across modules.
// Both C++ and TypeScript allow namespaces to be reopened. Keep the original
// AST intact for other generators and for descriptor serialization.
func EnumsFirst(blocks []*Namespace) []*Namespace {
	if len(blocks) < 2 {
		return blocks
	}
	var result []*Namespace
	for _, n := range blocks {
		if len(n.Enums) > 0 {
			result = append(result, &Namespace{Name: n.Name, Enums: n.Enums})
		}
	}
	for _, n := range blocks {
		rest := *n
		rest.Enums = nil
		if len(rest.Structs)+len(rest.Consts)+len(rest.Interfaces) > 0 || len(n.Enums) == 0 {
			result = append(result, &rest)
		}
	}
	return result
}
