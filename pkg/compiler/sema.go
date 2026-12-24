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

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/parser"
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
						fmt.Sprintf(i18n.Of(collector).Text("duplicate symbol %q (%s) in namespace %q (previously declared as %s at %s:%d)", "符号 %q（%s）在命名空间 %q 中重复（此前声明为 %s，位置 %s:%d）"),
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
				if checkDups && (m.Value < math.MinInt32 || m.Value > math.MaxInt32) {
					collector.AddError(spanFile(m.Span, fd.Name), m.Span.StartLine, m.Span.StartCol,
						fmt.Sprintf(i18n.Of(collector).Text("enum member %s::%s = %d is out of range for int32", "枚举成员 %s::%s = %d 超出 int32 范围"), e.SID, m.Name, m.Value))
				}
				if prevSpan, dup := seenInEnum[m.Name]; dup {
					if checkDups {
						collector.AddError(spanFile(m.Span, fd.Name), m.Span.StartLine, m.Span.StartCol,
							fmt.Sprintf(i18n.Of(collector).Text("duplicate enum member %q in enum %q (first defined at line %d)", "枚举成员 %q 在枚举 %q 中重复（首次定义于第 %d 行）"),
								m.Name, e.SID, prevSpan.StartLine))
					}
					continue
				}
				seenInEnum[m.Name] = m.Span
				nsMemberKey := ns.Name + "::" + m.Name
				if prev, exists := enumMemberInNs[nsMemberKey]; exists {
					if checkDups {
						collector.AddWarning(spanFile(m.Span, fd.Name), m.Span.StartLine, m.Span.StartCol,
							fmt.Sprintf(i18n.Of(collector).Text("enum member %q in %q collides with member in namespace %q (first defined at %s:%d)", "枚举成员 %q（%q）与命名空间 %q 中的成员冲突（首次定义于 %s:%d）"),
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
				fmt.Sprintf(i18n.Of(collector).Text("fixed-size array length must be positive, got %d", "定长数组长度必须为正数，实际为 %d"), v.ArraySize))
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
				fmt.Sprintf(i18n.Of(collector).Text("undefined type %q in namespace %q", "未定义类型 %q，所在命名空间为 %q"), v.Name, currentNs))
			return
		}
		v.ResolvedKind = kind
		v.ResolvedSID = sid
		v.ResolvedStruct = st
		v.ResolvedEnum = en
	}
}

// The extended Tars field header stores the tag in one byte.
const maxFieldTag = 255

func (p *DescriptorPool) validateStruct(fd *FileDescriptor, currentNs string, s *ast.Struct, collector parser.ErrorCollector) {
	seenTags := make(map[int]*ast.Field)
	seenNames := make(map[string]*ast.Field)

	for _, f := range s.Fields {
		if f.Tag < 0 {
			collector.AddError(spanFile(f.Span, fd.Name), f.Span.StartLine, f.Span.StartCol,
				fmt.Sprintf(i18n.Of(collector).Text("field %q in struct %q has negative tag %d", "字段 %q（结构体 %q）的标签 %d 为负数"), f.Name, s.SID, f.Tag))
		} else if f.Tag > maxFieldTag {
			collector.AddError(spanFile(f.Span, fd.Name), f.Span.StartLine, f.Span.StartCol,
				fmt.Sprintf(i18n.Of(collector).Text("field %q in struct %q has tag %d outside Tars range 0-%d", "字段 %q（结构体 %q）的标签 %d 超出 Tars 范围 0-%d"), f.Name, s.SID, f.Tag, maxFieldTag))
		}
		if prev, dup := seenTags[f.Tag]; dup {
			collector.AddError(spanFile(f.Span, fd.Name), f.Span.StartLine, f.Span.StartCol,
				fmt.Sprintf(i18n.Of(collector).Text("duplicate field tag %d in struct %q (used by both %q and %q)", "标签 %d 在结构体 %q 中重复（字段 %q 和 %q）"),
					f.Tag, s.SID, prev.Name, f.Name))
		} else {
			seenTags[f.Tag] = f
		}

		if prev, dup := seenNames[f.Name]; dup {
			collector.AddError(spanFile(f.Span, fd.Name), f.Span.StartLine, f.Span.StartCol,
				fmt.Sprintf(i18n.Of(collector).Text("duplicate field name %q in struct %q (first declared at tag %d)", "字段名 %q 在结构体 %q 中重复（首次声明时标签为 %d）"),
					f.Name, s.SID, prev.Tag))
		} else {
			seenNames[f.Name] = f
		}

		p.resolveAndValidateType(fd, currentNs, f.Type, f.Span, false, collector)
		if f.HasDefault {
			p.validateDefaultValue(fd, currentNs, f.Type, f.DefaultValue, f.Span,
				fmt.Sprintf(i18n.Of(collector).Text("field %s.%s", "字段 %s.%s"), s.Name, f.Name), collector)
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
			fmt.Sprintf(i18n.Of(collector).Text("key[...] references undefined struct %q", "key[...] 引用了未定义的结构体 %q"), kd.StructName))
		return
	}

	if len(kd.Fields) == 0 {
		collector.AddError(spanFile(kd.Span, fd.Name), kd.Span.StartLine, kd.Span.StartCol,
			fmt.Sprintf(i18n.Of(collector).Text("key[%s] must specify at least one field", "key[%s] 必须指定至少一个字段"), kd.StructName))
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
				fmt.Sprintf(i18n.Of(collector).Text("key[%s] references undefined field %q", "key[%s] 引用了未定义的字段 %q"), kd.StructName, kField))
			continue
		}
		if seenKeyField[kField] {
			collector.AddWarning(spanFile(kd.Span, fd.Name), kd.Span.StartLine, kd.Span.StartCol,
				fmt.Sprintf(i18n.Of(collector).Text("duplicate field %q in key[%s]", "字段 %q 在 key[%s] 中重复"), kField, kd.StructName))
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
				fmt.Sprintf(i18n.Of(collector).Text("duplicate operation %q in interface %q (first declared at line %d)", "方法 %q 在接口 %q 中重复（首次声明于第 %d 行）"),
					op.Name, iface.Name, prev.StartLine))
		} else {
			seenOps[op.Name] = op.Span
		}

		p.resolveAndValidateType(fd, currentNs, op.ReturnType, op.Span, true, collector)

		// Tag zero is reserved for the return value. Both in and out
		// parameters use their original one-based position on the wire.
		if len(op.Params) > maxFieldTag {
			collector.AddError(spanFile(op.Span, fd.Name), op.Span.StartLine, op.Span.StartCol,
				fmt.Sprintf(i18n.Of(collector).Text("operation %q.%q has %d parameters, maximum is %d including out parameters", "方法 %q.%q 有 %d 个参数，包含 out 参数在内最多允许 %d 个"),
					iface.Name, op.Name, len(op.Params), maxFieldTag))
		}
		seenParams := make(map[string]bool)
		routeKeyCount := 0
		for _, param := range op.Params {
			if seenParams[param.Name] {
				collector.AddError(spanFile(param.Span, fd.Name), param.Span.StartLine, param.Span.StartCol,
					fmt.Sprintf(i18n.Of(collector).Text("duplicate parameter name %q in operation %q.%q", "参数名 %q 在方法 %q.%q 中重复"),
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
				fmt.Sprintf(i18n.Of(collector).Text("operation %q.%q declares multiple routekey parameters", "方法 %q.%q 声明了多个 routekey 参数"), iface.Name, op.Name))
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
				fmt.Sprintf(i18n.Of(collector).Text("incompatible default value %q (const of type %s) for %s of type %s", "默认值 %q（类型为 %s 的常量）与 %s 的类型 %s 不兼容"),
					raw, c.Type.TypeName(), subject, t.TypeName()))
			return
		}
		// Check the final value against the destination even for narrowing,
		// sign changes and references through several constants.
		resolved, err := p.resolveLiteral(fd, currentNs, raw)
		if err != nil {
			collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol, err.Error())
			return
		}
		if b, ok := t.(*ast.BuiltinType); ok && (b.Kind == ast.KindString || b.Kind == ast.KindBool) {
			return
		}
		raw = resolved
	}
	// Enum members are integer constants in Tars and may be used as defaults
	// for integer fields (for example: optional int code = OK;).
	if b, ok := t.(*ast.BuiltinType); ok && isIntegerKind(b.Kind) {
		if value, found := p.lookupEnumMember(fd, currentNs, raw); found {
			raw = value
		}
	}

	switch v := t.(type) {
	case *ast.BuiltinType:
		switch v.Kind {
		case ast.KindBool:
			if raw != "true" && raw != "false" {
				collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
					fmt.Sprintf(i18n.Of(collector).Text("incompatible default value %q for bool %s (expected true or false)", "默认值 %q 与布尔类型 %s 不兼容（应为 true 或 false）"), raw, subject))
			}
		case ast.KindString:
			if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
				collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
					fmt.Sprintf(i18n.Of(collector).Text("incompatible default value %q for string %s (expected string literal)", "默认值 %q 与字符串类型 %s 不兼容（应为字符串字面量）"), raw, subject))
			}
		case ast.KindByte, ast.KindShort, ast.KindInt, ast.KindLong:
			var err error
			name := v.TypeName()
			if v.IsUnsigned {
				bits := v.UnsignedBits()
				name = map[int]string{8: "unsigned byte", 16: "unsigned short", 32: "unsigned int"}[bits]
				if strings.HasPrefix(raw, "-") {
					collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
						fmt.Sprintf(i18n.Of(collector).Text("negative default value %q for %s (%s)", "默认值 %q 不能为负数，类型为 %s（%s）"), raw, name, subject))
					return
				}
				_, err = strconv.ParseUint(raw, 0, bits)
			} else {
				bits := map[ast.BuiltinKind]int{ast.KindByte: 8, ast.KindShort: 16, ast.KindInt: 32, ast.KindLong: 64}[v.Kind]
				_, err = strconv.ParseInt(raw, 0, bits)
			}
			if err != nil {
				collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
					fmt.Sprintf(i18n.Of(collector).Text("incompatible default value %q for integer %s (%s): invalid or out of range", "默认值 %q 与整数类型 %s（%s）不兼容，值无效或超出范围"), raw, name, subject))
			}
		case ast.KindFloat, ast.KindDouble:
			raw = decimalFloatInput(raw)
			bits := 64
			if v.Kind == ast.KindFloat {
				bits = 32
			}
			f, err := strconv.ParseFloat(raw, bits)
			// ParseFloat silently rounds extremely small nonzero inputs to zero.
			// Check the significand, not the exponent (0e-50 is a valid zero).
			significand, _, _ := strings.Cut(strings.ToLower(raw), "e")
			if err == nil && f == 0 && strings.ContainsAny(significand, "123456789") {
				collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
					fmt.Sprintf(i18n.Of(collector).Text("floating-point default %q underflows to zero for %s (%s)", "浮点默认值 %q 在 %s（%s）中下溢为零"), raw, v.TypeName(), subject))
			} else if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
					fmt.Sprintf(i18n.Of(collector).Text("incompatible default value %q for floating-point %s (%s)", "默认值 %q 与浮点类型 %s（%s）不兼容"), raw, v.TypeName(), subject))
			}
		}

	case *ast.CustomType:
		switch v.ResolvedKind {
		case ast.ResolvedEnum:
			if v.ResolvedEnum == nil {
				return
			}
			if enumDefaultName(v.ResolvedEnum, raw) == "" {
				collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
					fmt.Sprintf(i18n.Of(collector).Text("incompatible default value %q for enum %s (%s)", "默认值 %q 与枚举 %s（%s）不兼容"), raw, v.ResolvedSID, subject))
			}
		case ast.ResolvedStruct:
			collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
				fmt.Sprintf(i18n.Of(collector).Text("struct %s (%s) cannot have a default value %q", "结构体 %s（%s）不能设置默认值 %q"), v.ResolvedSID, subject, raw))
		}

	case *ast.VectorType, *ast.MapType:
		collector.AddError(spanFile(span, fd.Name), span.StartLine, span.StartCol,
			fmt.Sprintf(i18n.Of(collector).Text("container type %s (%s) cannot have a default value %q", "容器类型 %s（%s）不能设置默认值 %q"), t.TypeName(), subject, raw))
	}
}

// A compatible integer constant can be written in hex. Backends which
// suffix floating literals with F or D would otherwise change the integer.
func decimalFloatInput(raw string) string {
	if n, err := strconv.ParseInt(raw, 0, 64); err == nil {
		return strconv.FormatInt(n, 10)
	}
	return raw
}

func (p *DescriptorPool) resolveLiteral(fd *FileDescriptor, namespace, value string) (string, error) {
	seen := make(map[*ast.Const]bool)
	for {
		c := p.lookupConst(fd, namespace, value)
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

// lookupEnumMember resolves an enum member used as an integer expression. The
// accepted forms mirror enum defaults: MEMBER, Enum::MEMBER, and
// Namespace::Enum::MEMBER. Bare members are limited to the current namespace.
func (p *DescriptorPool) lookupEnumMember(fd *FileDescriptor, currentNs, raw string) (string, bool) {
	parts := strings.Split(raw, "::")
	if len(parts) == 0 || parts[len(parts)-1] == "" {
		return "", false
	}
	memberName := parts[len(parts)-1]
	var enumSIDs []string
	switch len(parts) {
	case 1:
		for sid := range p.Enums {
			if strings.HasPrefix(sid, currentNs+"::") {
				enumSIDs = append(enumSIDs, sid)
			}
		}
	case 2:
		enumSIDs = append(enumSIDs, currentNs+"::"+parts[0])
	default:
		enumSIDs = append(enumSIDs, strings.Join(parts[:len(parts)-1], "::"))
	}
	sort.Strings(enumSIDs)
	for _, sid := range enumSIDs {
		e, ok := p.Enums[sid]
		if !ok || !p.isVisibleTo(fd, p.enumOwner[sid]) {
			continue
		}
		for _, m := range e.Members {
			if m.Name == memberName {
				return strconv.FormatInt(m.Value, 10), true
			}
		}
	}
	return "", false
}

func typesCompatibleForDefault(target, source ast.Type) bool {
	tb, tok := target.(*ast.BuiltinType)
	sb, sok := source.(*ast.BuiltinType)
	if tok && sok {
		if tb.Kind == sb.Kind {
			return true
		}
		// Integer conversions are range-checked after resolving references.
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

// Numeric defaults must denote a declared member. For aliases use the
// first declaration, while symbolic defaults retain their specified name.
func enumDefaultName(e *ast.Enum, raw string) string {
	if e == nil || raw == "" {
		return ""
	}
	n, err := strconv.ParseInt(raw, 0, 64)
	name := raw
	if i := strings.LastIndex(raw, "::"); i >= 0 {
		prefix := raw[:i]
		ns, _, _ := strings.Cut(e.SID, "::")
		if prefix != e.Name && prefix != ns && prefix != e.SID {
			return ""
		}
		name = raw[i+2:]
	}
	for _, m := range e.Members {
		if m.Name == name || (err == nil && m.Value == n) {
			return m.Name
		}
	}
	return ""
}

func spanFile(span ast.SourceSpan, fallback string) string {
	if span.File != "" {
		return span.File
	}
	return fallback
}

// FreeTagRange represents an inclusive range [Start, End] of unused field tags (End == -1 means protocol maximum).
type FreeTagRange struct {
	Start int
	End   int // -1 means "max" (255)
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

// ComputeFreeTags returns the sorted unused wire field tag ranges for a struct
// (mirroring `protoc --print_free_field_numbers`).
func ComputeFreeTags(s *ast.Struct) []FreeTagRange {
	if s == nil {
		return []FreeTagRange{{Start: 0, End: -1}}
	}
	used := make([]int, 0, len(s.Fields))
	seen := make(map[int]bool, len(s.Fields))
	for _, f := range s.Fields {
		if f.Tag >= 0 && f.Tag <= maxFieldTag && !seen[f.Tag] {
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
	if next <= maxFieldTag {
		ranges = append(ranges, FreeTagRange{Start: next, End: -1})
	}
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
