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
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/ast"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/parser"
)

type symbolEntry struct {
	kind string // "struct", "enum", "const", "interface"
	file *FileDescriptor
	span ast.SourceSpan
}

// LinkAndValidate builds the DescriptorPool symbol tables, links every CustomType to its
// concrete *ast.Struct or *ast.Enum, attaches key[] declarations, and validates:
//   - duplicate symbol names in a namespace
//   - duplicate field tags and field names in a struct
//   - undefined types and invalid void placements
//   - key[...] referencing missing structs or missing struct fields
//   - duplicate enum member names
//   - incompatible default values and const values
func (p *DescriptorPool) LinkAndValidate(collector parser.ErrorCollector) {
	if collector == nil {
		collector = parser.NewListErrorCollector()
	}

	// Pass 1: Index all symbols across all files (including IncludedNamespaces when built standalone)
	// and check duplicate symbol names per namespace.
	symbols := make(map[string]symbolEntry)
	enumMemberInNs := make(map[string]symbolEntry) // "Ns::MemberName" -> owner enum entry
	indexedNs := make(map[*ast.Namespace]bool)

	indexNamespace := func(fd *FileDescriptor, ns *ast.Namespace, checkDups bool) {
		if ns == nil || indexedNs[ns] {
			return
		}
		indexedNs[ns] = true

		checkAndRecord := func(name, kind string, span ast.SourceSpan) bool {
			sid := ns.Name + "::" + name
			if prev, exists := symbols[sid]; exists {
				if checkDups {
					collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
						fmt.Sprintf("duplicate symbol %q (%s) in namespace %q (previously declared as %s at %s:%d)",
							name, kind, ns.Name, prev.kind, spanFile(prev.span, prev.file.Name), prev.span.StartLine))
				}
				return false
			}
			symbols[sid] = symbolEntry{kind: kind, file: fd, span: span}
			return true
		}

		for _, c := range ns.Consts {
			if checkAndRecord(c.Name, "const", c.Span) {
				sid := ns.Name + "::" + c.Name
				p.Consts[sid] = c
				p.constOwner[sid] = fd
			}
		}

		for _, e := range ns.Enums {
			if e.SID == "" {
				e.SID = ns.Name + "::" + e.Name
			}
			if checkAndRecord(e.Name, "enum", e.Span) {
				p.Enums[e.SID] = e
				p.enumOwner[e.SID] = fd
			}
			// Check duplicate enum member names within the same enum (error) and across enums in same namespace (warning).
			seenInEnum := make(map[string]ast.SourceSpan)
			for _, m := range e.Members {
				if prevSpan, dup := seenInEnum[m.Name]; dup {
					if checkDups {
						collector.AddError(spanFile(m.Span, fd.Name), m.Span.StartLine, m.Span.StartCol,
							fmt.Sprintf("duplicate enum member %q in enum %q (first defined at line %d)",
								m.Name, e.SID, prevSpan.StartLine))
					}
					continue
				}
				seenInEnum[m.Name] = m.Span
				nsMemberKey := ns.Name + "::" + m.Name
				if prev, exists := enumMemberInNs[nsMemberKey]; exists {
					if checkDups {
						collector.AddWarning(spanFile(m.Span, fd.Name), m.Span.StartLine, m.Span.StartCol,
							fmt.Sprintf("enum member %q in %q collides with member in namespace %q (first defined at %s:%d)",
								m.Name, e.SID, ns.Name, spanFile(prev.span, prev.file.Name), prev.span.StartLine))
					}
				} else {
					enumMemberInNs[nsMemberKey] = symbolEntry{kind: "enum_member", file: fd, span: m.Span}
				}
			}
		}

		for _, s := range ns.Structs {
			if s.SID == "" {
				s.SID = ns.Name + "::" + s.Name
			}
			if checkAndRecord(s.Name, "struct", s.Span) {
				p.Structs[s.SID] = s
				p.structOwner[s.SID] = fd
			}
		}

		for _, iface := range ns.Interfaces {
			if checkAndRecord(iface.Name, "interface", iface.Span) {
				sid := ns.Name + "::" + iface.Name
				p.Interfaces[sid] = iface
				p.ifaceOwner[sid] = fd
			}
		}
	}

	// Index IncludedNamespaces first (when BuildPoolFromDocuments is called on standalone docs
	// whose includes weren't separate FileDescriptors), then primary namespaces in topological order.
	for _, fd := range p.Files {
		for _, ns := range fd.Document.IncludedNamespaces {
			indexNamespace(fd, ns, false)
		}
		for _, ns := range fd.Document.Namespaces {
			indexNamespace(fd, ns, true)
		}
	}

	// Pass 2: Resolve all CustomType references, validate struct fields, keys, interfaces, and defaults.
	for _, fd := range p.Files {
		for _, ns := range fd.Document.Namespaces {
			// Validate consts
			for _, c := range ns.Consts {
				p.resolveAndValidateType(fd, ns.Name, c.Type, c.Span, false, collector)
				p.validateDefaultValue(fd, ns.Name, c.Type, c.Value, c.Span, "const "+c.Name, collector)
			}

			// Validate structs
			for _, s := range ns.Structs {
				p.validateStruct(fd, ns.Name, s, collector)
			}

			// Validate key[...] declarations
			for _, kd := range ns.KeyDecls {
				p.validateKeyDecl(fd, ns.Name, kd, collector)
			}

			// Validate interfaces
			for _, iface := range ns.Interfaces {
				p.validateInterface(fd, ns.Name, iface, collector)
			}
		}
	}
}

func (p *DescriptorPool) isVisibleTo(fd, owner *FileDescriptor) bool {
	if fd == nil || owner == nil || fd == owner {
		return true
	}
	if vis, ok := p.visibleByFile[fd]; ok {
		return vis[owner]
	}
	return true
}

// ResolveType resolves a CustomType within currentNs (and optionally scoped to file visibility).
func (p *DescriptorPool) ResolveType(ct *ast.CustomType, currentNs string) (ast.ResolvedKind, string, *ast.Struct, *ast.Enum) {
	return p.resolveTypeForFile(nil, ct, currentNs)
}

func (p *DescriptorPool) resolveTypeForFile(fd *FileDescriptor, ct *ast.CustomType, currentNs string) (ast.ResolvedKind, string, *ast.Struct, *ast.Enum) {
	if ct == nil {
		return ast.ResolvedUnknown, "", nil, nil
	}

	candidates := make([]string, 0, 2)
	if ct.Namespace != "" {
		candidates = append(candidates, ct.Namespace+"::"+ct.TypeName_)
	} else {
		if currentNs != "" {
			candidates = append(candidates, currentNs+"::"+ct.TypeName_)
		}
		if ct.Name != "" && (currentNs == "" || ct.Name != currentNs+"::"+ct.TypeName_) {
			candidates = append(candidates, ct.Name)
		}
	}

	for _, sid := range candidates {
		if s, ok := p.Structs[sid]; ok {
			if fd == nil || p.isVisibleTo(fd, p.structOwner[sid]) {
				return ast.ResolvedStruct, sid, s, nil
			}
		}
		if e, ok := p.Enums[sid]; ok {
			if fd == nil || p.isVisibleTo(fd, p.enumOwner[sid]) {
				return ast.ResolvedEnum, sid, nil, e
			}
		}
	}
	return ast.ResolvedUnknown, "", nil, nil
}

func (p *DescriptorPool) resolveAndValidateType(
	fd *FileDescriptor,
	currentNs string,
	t ast.Type,
	fallbackSpan ast.SourceSpan,
	allowVoid bool,
	collector parser.ErrorCollector,
) {
	if t == nil {
		return
	}
	switch v := t.(type) {
	case *ast.BuiltinType:
		if v.Kind == ast.KindVoid && !allowVoid {
			collector.AddError(spanFile(fallbackSpan, fd.Name), fallbackSpan.StartLine, fallbackSpan.StartCol,
				"type 'void' is only permitted as an operation return type")
		}
	case *ast.VectorType:
		if v.IsArray && v.ArraySize <= 0 {
			collector.AddError(spanFile(fallbackSpan, fd.Name), fallbackSpan.StartLine, fallbackSpan.StartCol,
				fmt.Sprintf("fixed-size array length must be positive, got %d", v.ArraySize))
		}
		p.resolveAndValidateType(fd, currentNs, v.ElementType, fallbackSpan, false, collector)
	case *ast.MapType:
		p.resolveAndValidateType(fd, currentNs, v.KeyType, fallbackSpan, false, collector)
		p.resolveAndValidateType(fd, currentNs, v.ValueType, fallbackSpan, false, collector)
	case *ast.CustomType:
		span := v.Span
		if !span.IsValid() {
			span = fallbackSpan
		}
		kind, sid, st, en := p.resolveTypeForFile(fd, v, currentNs)
		if kind == ast.ResolvedUnknown {
			collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
				fmt.Sprintf("undefined type %q in namespace %q", v.Name, currentNs))
			return
		}
		v.ResolvedKind = kind
		v.ResolvedSID = sid
		v.ResolvedStruct = st
		v.ResolvedEnum = en
	}
}

func (p *DescriptorPool) validateStruct(fd *FileDescriptor, currentNs string, s *ast.Struct, collector parser.ErrorCollector) {
	seenTags := make(map[int]*ast.Field)
	seenNames := make(map[string]*ast.Field)

	for _, f := range s.Fields {
		if f.Tag < 0 {
			collector.AddError(spanFile(f.Span, fd.Name), f.Span.StartLine, f.Span.StartCol,
				fmt.Sprintf("field %q in struct %q has negative tag %d", f.Name, s.SID, f.Tag))
		}
		if prev, dup := seenTags[f.Tag]; dup {
			collector.AddError(spanFile(f.Span, fd.Name), f.Span.StartLine, f.Span.StartCol,
				fmt.Sprintf("duplicate field tag %d in struct %q (used by both %q and %q)",
					f.Tag, s.SID, prev.Name, f.Name))
		} else {
			seenTags[f.Tag] = f
		}

		if prev, dup := seenNames[f.Name]; dup {
			collector.AddError(spanFile(f.Span, fd.Name), f.Span.StartLine, f.Span.StartCol,
				fmt.Sprintf("duplicate field name %q in struct %q (first declared at tag %d)",
					f.Name, s.SID, prev.Tag))
		} else {
			seenNames[f.Name] = f
		}

		p.resolveAndValidateType(fd, currentNs, f.Type, f.Span, false, collector)
		if f.HasDefault {
			p.validateDefaultValue(fd, currentNs, f.Type, f.DefaultValue, f.Span,
				fmt.Sprintf("field %s.%s", s.Name, f.Name), collector)
		}
	}
}

func (p *DescriptorPool) validateKeyDecl(fd *FileDescriptor, currentNs string, kd *ast.KeyDecl, collector parser.ErrorCollector) {
	var targetSID string
	if strings.Contains(kd.StructName, "::") {
		targetSID = kd.StructName
	} else {
		targetSID = currentNs + "::" + kd.StructName
	}

	s, ok := p.Structs[targetSID]
	if !ok || !p.isVisibleTo(fd, p.structOwner[targetSID]) {
		collector.AddError(spanFile(kd.Span, fd.Name), kd.Span.StartLine, kd.Span.StartCol,
			fmt.Sprintf("key[...] references undefined struct %q", kd.StructName))
		return
	}

	if len(kd.Fields) == 0 {
		collector.AddError(spanFile(kd.Span, fd.Name), kd.Span.StartLine, kd.Span.StartCol,
			fmt.Sprintf("key[%s] must specify at least one field", kd.StructName))
		return
	}

	fieldSet := make(map[string]bool, len(s.Fields))
	for _, f := range s.Fields {
		fieldSet[f.Name] = true
	}

	seenKeyField := make(map[string]bool)
	for _, kField := range kd.Fields {
		if !fieldSet[kField] {
			collector.AddError(spanFile(kd.Span, fd.Name), kd.Span.StartLine, kd.Span.StartCol,
				fmt.Sprintf("key[%s] references undefined field %q", kd.StructName, kField))
			continue
		}
		if seenKeyField[kField] {
			collector.AddWarning(spanFile(kd.Span, fd.Name), kd.Span.StartLine, kd.Span.StartCol,
				fmt.Sprintf("duplicate field %q in key[%s]", kField, kd.StructName))
		}
		seenKeyField[kField] = true
	}

	// Ensure Keys is attached to the target struct (even if key[] was declared out of order).
	if len(s.Keys) == 0 {
		s.Keys = append([]string(nil), kd.Fields...)
	}
}

func (p *DescriptorPool) validateInterface(fd *FileDescriptor, currentNs string, iface *ast.Interface, collector parser.ErrorCollector) {
	seenOps := make(map[string]ast.SourceSpan)
	for _, op := range iface.Operations {
		if prev, dup := seenOps[op.Name]; dup {
			collector.AddError(spanFile(op.Span, fd.Name), op.Span.StartLine, op.Span.StartCol,
				fmt.Sprintf("duplicate operation %q in interface %q (first declared at line %d)",
					op.Name, iface.Name, prev.StartLine))
		} else {
			seenOps[op.Name] = op.Span
		}

		p.resolveAndValidateType(fd, currentNs, op.ReturnType, op.Span, true, collector)

		seenParams := make(map[string]bool)
		routeKeyCount := 0
		for _, param := range op.Params {
			if seenParams[param.Name] {
				collector.AddError(spanFile(param.Span, fd.Name), param.Span.StartLine, param.Span.StartCol,
					fmt.Sprintf("duplicate parameter name %q in operation %q.%q",
						param.Name, iface.Name, op.Name))
			}
			seenParams[param.Name] = true
			if param.IsRouteKey {
				routeKeyCount++
			}
			p.resolveAndValidateType(fd, currentNs, param.Type, param.Span, false, collector)
		}
		if routeKeyCount > 1 {
			collector.AddWarning(spanFile(op.Span, fd.Name), op.Span.StartLine, op.Span.StartCol,
				fmt.Sprintf("operation %q.%q declares multiple routekey parameters", iface.Name, op.Name))
		}
	}
}

func (p *DescriptorPool) validateDefaultValue(
	fd *FileDescriptor,
	currentNs string,
	t ast.Type,
	val string,
	span ast.SourceSpan,
	subject string,
	collector parser.ErrorCollector,
) {
	if t == nil {
		return
	}
	raw := strings.TrimSpace(val)

	// Allow referencing a declared const of compatible type.
	if c := p.lookupConst(fd, currentNs, raw); c != nil {
		if !typesCompatibleForDefault(t, c.Type) {
			collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
				fmt.Sprintf("incompatible default value %q (const of type %s) for %s of type %s",
					raw, c.Type.TypeName(), subject, t.TypeName()))
		}
		return
	}

	switch v := t.(type) {
	case *ast.BuiltinType:
		switch v.Kind {
		case ast.KindBool:
			if raw != "true" && raw != "false" {
				collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
					fmt.Sprintf("incompatible default value %q for bool %s (expected true or false)", raw, subject))
			}
		case ast.KindString:
			if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
				collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
					fmt.Sprintf("incompatible default value %q for string %s (expected string literal)", raw, subject))
			}
		case ast.KindByte, ast.KindShort, ast.KindInt, ast.KindLong:
			if v.IsUnsigned {
				if strings.HasPrefix(raw, "-") {
					collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
						fmt.Sprintf("negative default value %q for unsigned %s (%s)", raw, v.TypeName(), subject))
					return
				}
				if _, err := strconv.ParseUint(raw, 0, 64); err != nil {
					collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
						fmt.Sprintf("incompatible default value %q for integer %s (%s)", raw, v.TypeName(), subject))
				}
			} else {
				if _, err := strconv.ParseInt(raw, 0, 64); err != nil {
					collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
						fmt.Sprintf("incompatible default value %q for integer %s (%s)", raw, v.TypeName(), subject))
				}
			}
		case ast.KindFloat, ast.KindDouble:
			if f, err := strconv.ParseFloat(raw, 64); err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
					fmt.Sprintf("incompatible default value %q for floating-point %s (%s)", raw, v.TypeName(), subject))
			}
		}

	case *ast.CustomType:
		switch v.ResolvedKind {
		case ast.ResolvedEnum:
			if v.ResolvedEnum == nil {
				return
			}
			// Accept integer literal or valid member of this enum (bare or scoped).
			if _, err := strconv.ParseInt(raw, 0, 64); err == nil {
				return
			}
			if !enumHasMember(v.ResolvedEnum, raw) {
				collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
					fmt.Sprintf("incompatible default value %q for enum %s (%s)", raw, v.ResolvedSID, subject))
			}
		case ast.ResolvedStruct:
			collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
				fmt.Sprintf("struct %s (%s) cannot have a default value %q", v.ResolvedSID, subject, raw))
		}

	case *ast.VectorType, *ast.MapType:
		collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
			fmt.Sprintf("container type %s (%s) cannot have a default value %q", t.TypeName(), subject, raw))
	}
}

func (p *DescriptorPool) lookupConst(fd *FileDescriptor, currentNs, raw string) *ast.Const {
	if raw == "" || raw[0] == '"' || raw == "true" || raw == "false" {
		return nil
	}
	candidates := make([]string, 0, 2)
	if strings.Contains(raw, "::") {
		candidates = append(candidates, raw)
	} else {
		if currentNs != "" {
			candidates = append(candidates, currentNs+"::"+raw)
		}
		candidates = append(candidates, raw)
	}
	for _, sid := range candidates {
		if c, ok := p.Consts[sid]; ok && p.isVisibleTo(fd, p.constOwner[sid]) {
			return c
		}
	}
	return nil
}

func typesCompatibleForDefault(target, source ast.Type) bool {
	tb, tok := target.(*ast.BuiltinType)
	sb, sok := source.(*ast.BuiltinType)
	if tok && sok {
		if tb.Kind == sb.Kind {
			return true
		}
		// Allow integer widening and integer -> float/double consts
		if isIntegerKind(tb.Kind) && isIntegerKind(sb.Kind) {
			return true
		}
		if (tb.Kind == ast.KindFloat || tb.Kind == ast.KindDouble) &&
			(isIntegerKind(sb.Kind) || sb.Kind == ast.KindFloat || sb.Kind == ast.KindDouble) {
			return true
		}
		return false
	}
	if tc, ok := target.(*ast.CustomType); ok && tc.ResolvedKind == ast.ResolvedEnum && sok && isIntegerKind(sb.Kind) {
		return true
	}
	return target.TypeName() == source.TypeName()
}

func isIntegerKind(k ast.BuiltinKind) bool {
	switch k {
	case ast.KindByte, ast.KindShort, ast.KindInt, ast.KindLong:
		return true
	default:
		return false
	}
}

func enumHasMember(e *ast.Enum, raw string) bool {
	if e == nil || raw == "" || raw[0] == '"' {
		return false
	}
	// Strip optional leading namespace and/or enum name prefix:
	//   MEMBER
	//   EnumName::MEMBER
	//   Ns::MEMBER
	//   Ns::EnumName::MEMBER
	parts := strings.Split(raw, "::")
	memberName := parts[len(parts)-1]

	// If qualified, check prefix matches enum's namespace and/or enum name.
	if len(parts) == 2 {
		enumNs := ""
		if idx := strings.LastIndex(e.SID, "::"); idx >= 0 {
			enumNs = e.SID[:idx]
		}
		if parts[0] != e.Name && parts[0] != enumNs {
			return false
		}
	} else if len(parts) >= 3 {
		enumNs := ""
		if idx := strings.LastIndex(e.SID, "::"); idx >= 0 {
			enumNs = e.SID[:idx]
		}
		prefixNs := strings.Join(parts[:len(parts)-2], "::")
		if prefixNs != enumNs || parts[len(parts)-2] != e.Name {
			return false
		}
	}

	for _, m := range e.Members {
		if m.Name == memberName {
			return true
		}
	}
	return false
}

func spanFile(span ast.SourceSpan, fallback string) string {
	if span.File != "" {
		return span.File
	}
	return fallback
}

// FreeTagRange represents an inclusive range [Start, End] of unused field tags (End == -1 means unbounded/max).
type FreeTagRange struct {
	Start int
	End   int // -1 means "max" (open-ended)
}

func (r FreeTagRange) String() string {
	if r.End < 0 {
		return fmt.Sprintf("%d-max", r.Start)
	}
	if r.Start == r.End {
		return strconv.Itoa(r.Start)
	}
	return fmt.Sprintf("%d-%d", r.Start, r.End)
}

// ComputeFreeTags returns the sorted unused non-negative field tag ranges for a struct
// (mirroring `protoc --print_free_field_numbers`).
func ComputeFreeTags(s *ast.Struct) []FreeTagRange {
	if s == nil {
		return []FreeTagRange{{Start: 0, End: -1}}
	}
	used := make([]int, 0, len(s.Fields))
	seen := make(map[int]bool, len(s.Fields))
	for _, f := range s.Fields {
		if f.Tag >= 0 && !seen[f.Tag] {
			seen[f.Tag] = true
			used = append(used, f.Tag)
		}
	}
	sort.Ints(used)

	var ranges []FreeTagRange
	next := 0
	for _, tag := range used {
		if tag > next {
			ranges = append(ranges, FreeTagRange{Start: next, End: tag - 1})
		}
		next = tag + 1
	}
	ranges = append(ranges, FreeTagRange{Start: next, End: -1})
	return ranges
}

// FormatFreeTags formats free tag numbers for every struct in the given FileDescriptors.
func FormatFreeTags(files []*FileDescriptor) string {
	var sb strings.Builder
	for _, fd := range files {
		if fd == nil || fd.Document == nil {
			continue
		}
		for _, ns := range fd.Document.Namespaces {
			for _, s := range ns.Structs {
				ranges := ComputeFreeTags(s)
				parts := make([]string, len(ranges))
				for i, r := range ranges {
					parts[i] = r.String()
				}
				sid := s.SID
				if sid == "" {
					sid = ns.Name + "::" + s.Name
				}
				sb.WriteString(fmt.Sprintf("%-40s free: %s\n", sid, strings.Join(parts, " ")))
			}
		}
	}
	return sb.String()
}
