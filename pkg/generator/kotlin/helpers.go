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

package kotlin

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/TarsCloud/protoc/pkg/ast"
)

// kotlinHardKeywords lists all Kotlin hard keywords that must be backtick-escaped
// when used as identifiers (field names, method names, parameter names, types, package segments).
var kotlinHardKeywords = map[string]bool{
	"as":        true,
	"break":     true,
	"class":     true,
	"continue":  true,
	"do":        true,
	"else":      true,
	"false":     true,
	"for":       true,
	"fun":       true,
	"if":        true,
	"in":        true,
	"interface": true,
	"is":        true,
	"null":      true,
	"object":    true,
	"package":   true,
	"return":    true,
	"super":     true,
	"this":      true,
	"throw":     true,
	"true":      true,
	"try":       true,
	"typealias": true,
	"typeof":    true,
	"val":       true,
	"var":       true,
	"when":      true,
	"while":     true,
}

// ktIdent escapes name with Kotlin backticks if it is a Kotlin hard keyword.
func ktIdent(name string) string {
	if kotlinHardKeywords[name] {
		return "`" + name + "`"
	}
	return name
}

// escapePackage escapes any Kotlin hard-keyword segment in a dot-separated package name.
func escapePackage(pkg string) string {
	if pkg == "" {
		return ""
	}
	parts := strings.Split(pkg, ".")
	for i, part := range parts {
		parts[i] = ktIdent(part)
	}
	return strings.Join(parts, ".")
}

// firstUpStr uppercases the first ASCII letter of s.
func firstUpStr(s string) string {
	if len(s) == 0 {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// quoteKotlinString formats a Go string into a safe Kotlin string literal,
// escaping `$` so Kotlin string template interpolation is never accidentally triggered.
func quoteKotlinString(s string) string {
	var sb strings.Builder
	sb.Grow(len(s) + 2)
	sb.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			sb.WriteString(`\\`)
		case '"':
			sb.WriteString(`\"`)
		case '$':
			sb.WriteString(`\$`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		case '\b':
			sb.WriteString(`\b`)
		default:
			if r < 0x20 || r == 0x7f {
				sb.WriteString(fmt.Sprintf(`\u%04x`, r))
			} else {
				sb.WriteRune(r)
			}
		}
	}
	sb.WriteByte('"')
	return sb.String()
}

// unwrapQuotedString strips a single layer of enclosing double quotes if present.
func unwrapQuotedString(raw string) string {
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		return raw[1 : len(raw)-1]
	}
	return raw
}

// importTracker collects sorted, collision-free Kotlin imports for a single generated file.
type importTracker struct {
	currentPkg string
	imports    map[string]bool   // full import path -> true
	bySimple   map[string]string // simple class name -> full import path
	reserved   map[string]bool   // local namespace & stdlib/runtime simple names that cannot be shadowed
}

func newImportTracker(currentPkg string, localSymbols map[string]bool) *importTracker {
	reserved := map[string]bool{
		"Any": true, "Unit": true, "Boolean": true, "Byte": true, "Short": true,
		"Int": true, "Long": true, "Float": true, "Double": true, "String": true,
		"ByteArray": true, "List": true, "MutableList": true, "Map": true, "MutableMap": true,
		"StringBuilder": true, "Throwable": true, "Void": true, "Comparable": true,
		// Reserve Tars/JDK runtime simple names so conditionally imported runtime classes
		// can never collide with a cross-namespace user type of the same name.
		"Holder": true, "Servant": true, "TarsStruct": true, "TarsStructProperty": true,
		"TarsStructBase": true, "TarsInputStream": true, "TarsOutputStream": true,
		"TarsDisplayer": true, "TarsUtil": true, "TarsCallback": true, "TarsContext": true,
		"TarsHolder": true, "TarsMethodParameter": true, "TarsRouteKey": true,
		"TarsProxyDescriptor": true, "TarsProxyInvoker": true, "AbstractTarsProxy": true,
		"TarsBodyWriter": true, "TarsBodyReader": true, "TarsAbstractCallback": true,
		"TarsDispatchableServant": true, "TarsServantDispatcher": true,
		"TarsServantRequest": true, "TarsServantResponse": true,
		"CompletableFuture": true, "CompletionException": true, "Consumer": true, "Charset": true,
	}
	for sym := range localSymbols {
		reserved[sym] = true
	}
	return &importTracker{
		currentPkg: currentPkg,
		imports:    make(map[string]bool),
		bySimple:   make(map[string]string),
		reserved:   reserved,
	}
}

// addRuntime registers a Tars/JDK/Kotlin runtime import (e.g. "com.qq.tars.protocol.tars.TarsInputStream").
func (it *importTracker) addRuntime(fqn string) {
	if it == nil || fqn == "" {
		return
	}
	it.imports[fqn] = true
	if idx := strings.LastIndex(fqn, "."); idx >= 0 {
		simple := fqn[idx+1:]
		it.bySimple[simple] = fqn
		it.reserved[simple] = true
	}
}

// useType resolves a type in targetPkg with raw simple name typeName.
// It emits a clean import and returns the short name when unambiguous, or returns
// the fully-qualified Kotlin name if a simple-name collision would occur.
func (it *importTracker) useType(targetPkg, typeName string) string {
	escapedName := ktIdent(typeName)
	if targetPkg == "" || targetPkg == it.currentPkg {
		return escapedName
	}

	fqn := escapePackage(targetPkg) + "." + escapedName
	if existing, ok := it.bySimple[typeName]; ok {
		if existing == fqn {
			return escapedName
		}
		return fqn
	}
	if it.reserved[typeName] {
		return fqn
	}
	it.imports[fqn] = true
	it.bySimple[typeName] = fqn
	return escapedName
}

// sorted returns all collected imports in deterministic lexicographical order.
func (it *importTracker) sorted() []string {
	if it == nil || len(it.imports) == 0 {
		return nil
	}
	res := make([]string, 0, len(it.imports))
	for imp := range it.imports {
		res = append(res, imp)
	}
	sort.Strings(res)
	return res
}

// assembleFile combines standard file header, package declaration, sorted imports, and rendered body.
func (g *Generator) assembleFile(ns *ast.Namespace, imp *importTracker, body string) []byte {
	var sb strings.Builder
	g.printHead(&sb)

	pkg := g.getPackageName(ns)
	if pkg != "" {
		sb.WriteString(fmt.Sprintf("package %s\n\n", escapePackage(pkg)))
	}

	imports := imp.sorted()
	if len(imports) > 0 {
		for _, path := range imports {
			sb.WriteString(fmt.Sprintf("import %s\n", path))
		}
		sb.WriteString("\n")
	}

	sb.WriteString(body)
	return []byte(sb.String())
}

func (g *Generator) printHead(sb *strings.Builder) {
	sb.WriteString("// **********************************************************************\n")
	sb.WriteString("// This file was generated by a TARS parser!\n")
	sb.WriteString("// TARS version 2.0.0.\n")
	sb.WriteString("// **********************************************************************\n\n")
}

func (g *Generator) getPackageName(ns *ast.Namespace) string {
	return g.getPackageNameByName(ns.Name)
}

func (g *Generator) getPackageNameByName(nsName string) string {
	if g.opts.PackageOverride != "" && (len(g.docNamespaces) == 0 || g.docNamespaces[strings.ToLower(nsName)]) {
		return g.opts.PackageOverride
	}
	if g.opts.PackagePrefix != "" {
		prefix := g.opts.PackagePrefix
		if !strings.HasSuffix(prefix, ".") {
			prefix += "."
		}
		return prefix + strings.ToLower(nsName)
	}
	return strings.ToLower(nsName)
}

func (g *Generator) localSymbolsFor(ns *ast.Namespace) map[string]bool {
	if ns == nil {
		return nil
	}
	return g.nsLocalSymbols[strings.ToLower(ns.Name)]
}

// emitKDoc writes a KDoc block (`/** ... */`) using any LeadingComments/TrailingComments attached
// to the AST node (populated when running under the enhanced parser), falling back to fallbackDoc.
func emitKDoc(sb *strings.Builder, indent string, node any, fallbackDoc string) {
	lines := extractNodeCommentLines(node)
	if len(lines) == 0 {
		if fb := strings.TrimSpace(fallbackDoc); fb != "" {
			lines = normalizeCommentLines(fb)
		}
	}
	if len(lines) == 0 {
		return
	}
	sb.WriteString(indent + "/**\n")
	for _, line := range lines {
		if line == "" {
			sb.WriteString(indent + " *\n")
		} else {
			// Neutralize KDoc closing and nested block-comment openers without
			// re-introducing either sequence across replacement boundaries.
			safe := strings.ReplaceAll(line, "*/", "* /")
			safe = strings.ReplaceAll(safe, "/*", "/ *")
			sb.WriteString(indent + " * " + safe + "\n")
		}
	}
	sb.WriteString(indent + " */\n")
}

// extractNodeCommentLines reads optional LeadingComments / TrailingComments fields on AST nodes
// if present (supporting forward compatibility with AST comment metadata without tight coupling).
func extractNodeCommentLines(node any) []string {
	if node == nil {
		return nil
	}
	var out []string
	if leading := strings.TrimSpace(readOptionalStringField(node, "LeadingComments")); leading != "" {
		out = append(out, normalizeCommentLines(leading)...)
	}
	if trailing := strings.TrimSpace(readOptionalStringField(node, "TrailingComments")); trailing != "" {
		out = append(out, normalizeCommentLines(trailing)...)
	}
	return out
}

func readOptionalStringField(node any, fieldName string) string {
	rv := reflect.ValueOf(node)
	for rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return ""
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return ""
	}
	f := rv.FieldByName(fieldName)
	if !f.IsValid() || f.Kind() != reflect.String {
		return ""
	}
	return f.String()
}

func normalizeCommentLines(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	raw = strings.TrimSpace(raw)
	// Strip outer /* ... */ wrapper if preserved verbatim
	if strings.HasPrefix(raw, "/**") && strings.HasSuffix(raw, "*/") && len(raw) >= 5 {
		raw = raw[3 : len(raw)-2]
	} else if strings.HasPrefix(raw, "/*") && strings.HasSuffix(raw, "*/") && len(raw) >= 4 {
		raw = raw[2 : len(raw)-2]
	}
	rawLines := strings.Split(raw, "\n")
	var out []string
	for _, line := range rawLines {
		l := strings.TrimSpace(line)
		l = strings.TrimPrefix(l, "//")
		l = strings.TrimPrefix(l, "*")
		l = strings.TrimSpace(l)
		out = append(out, l)
	}
	// Trim leading/trailing empty lines
	for len(out) > 0 && out[0] == "" {
		out = out[1:]
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// Type classification helpers

func (g *Generator) isVoidType(t ast.Type) bool {
	if t == nil {
		return true
	}
	bt, ok := t.(*ast.BuiltinType)
	return ok && bt.Kind == ast.KindVoid
}

func (g *Generator) isStringType(t ast.Type) bool {
	if bt, ok := t.(*ast.BuiltinType); ok && bt.Kind == ast.KindString {
		return true
	}
	// Legacy compatibility with TarsJava .tars files using capitalized `String`
	if ct, ok := t.(*ast.CustomType); ok && ct.Namespace == "" && ct.TypeName_ == "String" {
		return true
	}
	return false
}

func (g *Generator) isByteVector(v *ast.VectorType) bool {
	bt, ok := v.ElementType.(*ast.BuiltinType)
	return ok && bt.Kind == ast.KindByte && !bt.IsUnsigned
}

func (g *Generator) isStringMapType(t ast.Type) bool {
	if mt, ok := t.(*ast.MapType); ok {
		return g.isStringType(mt.KeyType) && g.isStringType(mt.ValueType)
	}
	return false
}

func (g *Generator) isMapType(t ast.Type) bool {
	_, ok := t.(*ast.MapType)
	return ok
}

func (g *Generator) isVectorType(t ast.Type) bool {
	_, ok := t.(*ast.VectorType)
	return ok
}

func (g *Generator) isCustomType(t ast.Type) bool {
	_, ok := t.(*ast.CustomType)
	return ok
}

func (g *Generator) isEnum(ns *ast.Namespace, t ast.Type) bool {
	ct, ok := t.(*ast.CustomType)
	if ok && ct.ResolvedEnum != nil {
		return true
	}
	if !ok {
		return false
	}
	if ct.Namespace != "" {
		if g.enumsByFull[ct.Namespace+"::"+ct.TypeName_] {
			return true
		}
		if g.structsByFull[ct.Namespace+"::"+ct.TypeName_] {
			return false
		}
		// Case-insensitive namespace fallback
		for full := range g.enumsByFull {
			if strings.EqualFold(full, ct.Namespace+"::"+ct.TypeName_) {
				return true
			}
		}
		return false
	}
	if ns != nil {
		localKey := ns.Name + "::" + ct.TypeName_
		if g.enumsByFull[localKey] {
			return true
		}
		if g.structsByFull[localKey] {
			return false
		}
	}
	return g.enumsByShort[ct.TypeName_]
}

func (g *Generator) isStructType(ns *ast.Namespace, t ast.Type) bool {
	if g.isStringType(t) || g.isEnum(ns, t) {
		return false
	}
	return g.isCustomType(t)
}

func (g *Generator) isOptionalStructField(ns *ast.Namespace, f *ast.Field) bool {
	return !f.IsRequired && g.isStructType(ns, f.Type)
}

func (g *Generator) needsStructCacheVar(ns *ast.Namespace, t ast.Type) bool {
	if g.isStringType(t) || g.isEnum(ns, t) || g.isStringMapType(t) {
		return false
	}
	return g.isCustomType(t) || g.isMapType(t) || g.isVectorType(t)
}

func (g *Generator) needsRpcCacheVar(ns *ast.Namespace, t ast.Type) bool {
	if t == nil || g.isVoidType(t) || g.isStringType(t) || g.isEnum(ns, t) || g.isStringMapType(t) {
		return false
	}
	if vt, ok := t.(*ast.VectorType); ok {
		return !g.isByteVector(vt)
	}
	return g.isCustomType(t) || g.isMapType(t)
}

// resolveCustomTypeTarget returns the target Kotlin package and raw type name for a CustomType.
func (g *Generator) resolveCustomTypeTarget(ns *ast.Namespace, ct *ast.CustomType) (string, string) {
	if ct.Namespace != "" {
		return g.getPackageNameByName(ct.Namespace), ct.TypeName_
	}
	if ns != nil {
		localKey := ns.Name + "::" + ct.TypeName_
		if g.structsByFull[localKey] || g.enumsByFull[localKey] {
			return g.getPackageName(ns), ct.TypeName_
		}
	}
	if targetNs := g.structNsByShort[ct.TypeName_]; targetNs != "" {
		return g.getPackageNameByName(targetNs), ct.TypeName_
	}
	if targetNs := g.enumNsByShort[ct.TypeName_]; targetNs != "" {
		return g.getPackageNameByName(targetNs), ct.TypeName_
	}
	if ns != nil {
		return g.getPackageName(ns), ct.TypeName_
	}
	return "", ct.TypeName_
}

// toKotlinType maps a Tars AST type to its idiomatic non-null Kotlin JVM type,
// registering cross-namespace imports into imp as needed.
func (g *Generator) toKotlinType(ns *ast.Namespace, t ast.Type, imp *importTracker) string {
	if g.isStringType(t) {
		return "String"
	}
	switch v := t.(type) {
	case *ast.BuiltinType:
		switch v.Kind {
		case ast.KindVoid:
			return "Unit"
		case ast.KindBool:
			if g.localSymbolsFor(ns)["Boolean"] {
				return "kotlin.Boolean"
			}
			return "Boolean"
		case ast.KindByte:
			if v.IsUnsigned {
				return "Short"
			}
			return "Byte"
		case ast.KindShort:
			// parser.go already promotes `unsigned byte` -> KindShort
			return "Short"
		case ast.KindInt:
			// parser.go already promotes `unsigned short` -> KindInt
			return "Int"
		case ast.KindLong:
			// parser.go already promotes `unsigned int` -> KindLong
			return "Long"
		case ast.KindFloat:
			return "Float"
		case ast.KindDouble:
			return "Double"
		case ast.KindString:
			return "String"
		}
	case *ast.VectorType:
		if g.isByteVector(v) {
			return "ByteArray"
		}
		return fmt.Sprintf("MutableList<%s>", g.toKotlinType(ns, v.ElementType, imp))
	case *ast.MapType:
		return fmt.Sprintf("MutableMap<%s, %s>",
			g.toKotlinType(ns, v.KeyType, imp),
			g.toKotlinType(ns, v.ValueType, imp))
	case *ast.CustomType:
		if g.isEnum(ns, t) {
			return "Int"
		}
		targetPkg, typeName := g.resolveCustomTypeTarget(ns, v)
		if imp != nil {
			return imp.useType(targetPkg, typeName)
		}
		if targetPkg != "" && (ns == nil || targetPkg != g.getPackageName(ns)) {
			return escapePackage(targetPkg) + "." + ktIdent(typeName)
		}
		return ktIdent(typeName)
	}
	return "Any"
}

// toKotlinFieldType maps a struct field to its Kotlin property type.
// Optional nested structs are nullable (to allow optional presence & recursive structs);
// scalars, strings, byte arrays, vectors, maps, and required nested structs are non-null.
func (g *Generator) toKotlinFieldType(ns *ast.Namespace, f *ast.Field, imp *importTracker) string {
	base := g.toKotlinType(ns, f.Type, imp)
	if g.isOptionalStructField(ns, f) {
		return base + "?"
	}
	return base
}

// getBuiltinDefault returns a valid Kotlin expression for the zero value of a builtin type.
func (g *Generator) getBuiltinDefault(bt *ast.BuiltinType) string {
	switch bt.Kind {
	case ast.KindBool:
		return "false"
	case ast.KindString:
		return `""`
	case ast.KindByte:
		if bt.IsUnsigned {
			return "0.toShort()"
		}
		return "0.toByte()"
	case ast.KindShort:
		return "0.toShort()"
	case ast.KindInt:
		return "0"
	case ast.KindLong:
		return "0L"
	case ast.KindFloat:
		return "0.0f"
	case ast.KindDouble:
		return "0.0"
	}
	return "null"
}

// getKotlinTypeDefault returns the default value expression for a non-null Kotlin type.
func (g *Generator) getKotlinTypeDefault(ns *ast.Namespace, t ast.Type, imp *importTracker) string {
	if g.isStringType(t) {
		return `""`
	}
	switch v := t.(type) {
	case *ast.BuiltinType:
		return g.getBuiltinDefault(v)
	case *ast.VectorType:
		if g.isByteVector(v) {
			if v.IsArray && v.ArraySize > 0 {
				return fmt.Sprintf("ByteArray(%d)", v.ArraySize)
			}
			return "ByteArray(0)"
		}
		if v.IsArray && v.ArraySize > 0 {
			elemDefault := g.getKotlinTypeDefault(ns, v.ElementType, imp)
			return fmt.Sprintf("MutableList(%d) { %s }", v.ArraySize, elemDefault)
		}
		return "mutableListOf()"
	case *ast.MapType:
		return "mutableMapOf()"
	case *ast.CustomType:
		if g.isEnum(ns, t) {
			return "0"
		}
		return g.toKotlinType(ns, t, imp) + "()"
	}
	return "null"
}

// getKotlinFieldDefault returns the default initializer expression for a struct field.
func (g *Generator) getKotlinFieldDefault(ns *ast.Namespace, f *ast.Field, imp *importTracker) string {
	if f.HasDefault && f.DefaultValue != "" {
		return g.formatLiteralValue(ns, f.Type, f.DefaultValue, imp)
	}
	if g.isOptionalStructField(ns, f) {
		return "null"
	}
	return g.getKotlinTypeDefault(ns, f.Type, imp)
}

// formatLiteralValue formats an IDL constant/default value into a valid Kotlin expression.
func (g *Generator) formatLiteralValue(ns *ast.Namespace, t ast.Type, value string, imp *importTracker) string {
	if g.isStringType(t) {
		return quoteKotlinString(unwrapQuotedString(value))
	}
	if g.isEnum(ns, t) {
		if _, err := strconv.ParseInt(value, 0, 64); err == nil {
			return value
		}
		return g.resolveEnumDefault(ns, t, value, imp)
	}
	if bt, ok := t.(*ast.BuiltinType); ok {
		switch bt.Kind {
		case ast.KindBool:
			if strings.EqualFold(value, "true") || value == "1" {
				return "true"
			}
			return "false"
		case ast.KindByte:
			if bt.IsUnsigned {
				return formatShortExpr(value)
			}
			return formatByteExpr(value)
		case ast.KindShort:
			return formatShortExpr(value)
		case ast.KindInt:
			return value
		case ast.KindLong:
			return longLiteral(value)
		case ast.KindFloat:
			return formatFloatLiteral(value)
		case ast.KindDouble:
			return formatDoubleLiteral(value)
		}
	}
	return value
}

// formatConstValue formats a Kotlin constant value and reports whether it can be declared
// as a compile-time `const val` (true) or requires `@JvmField val` (false).
func (g *Generator) formatConstValue(ns *ast.Namespace, t ast.Type, value string, imp *importTracker) (string, bool) {
	if g.isStringType(t) {
		return quoteKotlinString(unwrapQuotedString(value)), true
	}
	if g.isEnum(ns, t) {
		if _, err := strconv.ParseInt(value, 0, 64); err == nil {
			return value, true
		}
		// Enum.MEMBER.value() is a function call, not a Kotlin compile-time const val.
		return g.resolveEnumDefault(ns, t, value, imp), false
	}
	if bt, ok := t.(*ast.BuiltinType); ok {
		switch bt.Kind {
		case ast.KindBool:
			if strings.EqualFold(value, "true") || value == "1" {
				return "true", true
			}
			return "false", true
		case ast.KindByte:
			if bt.IsUnsigned {
				if n, err := strconv.ParseInt(value, 0, 64); err == nil && n >= math.MinInt16 && n <= math.MaxInt16 {
					return value, true
				}
				return formatShortExpr(value), false
			}
			if n, err := strconv.ParseInt(value, 0, 64); err == nil && n >= math.MinInt8 && n <= math.MaxInt8 {
				return value, true
			}
			return formatByteExpr(value), false
		case ast.KindShort:
			if n, err := strconv.ParseInt(value, 0, 64); err == nil && n >= math.MinInt16 && n <= math.MaxInt16 {
				return value, true
			}
			return formatShortExpr(value), false
		case ast.KindInt:
			return value, true
		case ast.KindLong:
			return longLiteral(value), true
		case ast.KindFloat:
			return formatFloatLiteral(value), true
		case ast.KindDouble:
			return formatDoubleLiteral(value), true
		}
	}
	return g.formatLiteralValue(ns, t, value, imp), false
}

func formatByteExpr(value string) string {
	v := strings.TrimSpace(value)
	if strings.HasPrefix(v, "-") || strings.HasPrefix(v, "+") {
		return fmt.Sprintf("(%s).toByte()", v)
	}
	return v + ".toByte()"
}

func formatShortExpr(value string) string {
	v := strings.TrimSpace(value)
	if strings.HasPrefix(v, "-") || strings.HasPrefix(v, "+") {
		return fmt.Sprintf("(%s).toShort()", v)
	}
	return v + ".toShort()"
}

func formatFloatLiteral(value string) string {
	v := strings.TrimSpace(value)
	v = strings.TrimRight(v, "fFdD")
	if !strings.ContainsAny(v, ".eE") {
		v += ".0"
	}
	return v + "f"
}

func formatDoubleLiteral(value string) string {
	v := strings.TrimSpace(value)
	v = strings.TrimRight(v, "dDfF")
	if !strings.ContainsAny(v, ".eE") {
		v += ".0"
	}
	return v
}

func (g *Generator) resolveEnumDefault(ns *ast.Namespace, t ast.Type, rawValue string, imp *importTracker) string {
	memberName := rawValue
	memberNs := ""
	if idx := strings.LastIndex(rawValue, "::"); idx >= 0 {
		memberNs = rawValue[:idx]
		memberName = rawValue[idx+2:]
	}

	if ct, ok := t.(*ast.CustomType); ok {
		enumName := ct.TypeName_
		enumNs := ct.Namespace
		if enumNs == "" && memberNs != "" {
			enumNs = memberNs
		}
		if enumNs == "" {
			if resolvedNs := g.enumNsByShort[enumName]; resolvedNs != "" {
				enumNs = resolvedNs
			} else if ns != nil {
				enumNs = ns.Name
			}
		}
		targetPkg := g.getPackageNameByName(enumNs)
		enumRef := ktIdent(enumName)
		if imp != nil {
			enumRef = imp.useType(targetPkg, enumName)
		} else if ns == nil || targetPkg != g.getPackageName(ns) {
			enumRef = escapePackage(targetPkg) + "." + ktIdent(enumName)
		}
		return fmt.Sprintf("%s.%s.value()", enumRef, ktIdent(memberName))
	}
	return rawValue
}

// genCacheExpr produces an inline, type-exact Kotlin expression constructing a
// prototype cache value for TarsInputStream.read / readArray / readMap.
func (g *Generator) genCacheExpr(ns *ast.Namespace, t ast.Type, imp *importTracker) string {
	if g.isStringType(t) {
		return `""`
	}
	switch v := t.(type) {
	case *ast.CustomType:
		if g.isEnum(ns, t) {
			return "0"
		}
		return g.toKotlinType(ns, t, imp) + "()"
	case *ast.MapType:
		keyType := g.toKotlinType(ns, v.KeyType, imp)
		valType := g.toKotlinType(ns, v.ValueType, imp)
		keyExpr := g.genCacheExpr(ns, v.KeyType, imp)
		valExpr := g.genCacheExpr(ns, v.ValueType, imp)
		return fmt.Sprintf("hashMapOf<%s, %s>(%s to %s)", keyType, valType, keyExpr, valExpr)
	case *ast.VectorType:
		if g.isByteVector(v) {
			return "byteArrayOf(0.toByte())"
		}
		elemType := g.toKotlinType(ns, v.ElementType, imp)
		elemExpr := g.genCacheExpr(ns, v.ElementType, imp)
		return fmt.Sprintf("arrayListOf<%s>(%s)", elemType, elemExpr)
	case *ast.BuiltinType:
		return g.getBuiltinDefault(v)
	}
	return "Any()"
}

// genStreamReadExpr generates a null-safe Kotlin expression that reads a value of type t
// from streamVar at tag.
func (g *Generator) genStreamReadExpr(streamVar string, ns *ast.Namespace, t ast.Type, cacheVar string, tag int, isRequire bool, imp *importTracker) string {
	if g.isStringType(t) {
		return fmt.Sprintf(`%s.read("", %d, %t)`, streamVar, tag, isRequire)
	}
	if g.isStringMapType(t) {
		return fmt.Sprintf("%s.readStringMap(%d, %t)", streamVar, tag, isRequire)
	}
	if g.isMapType(t) {
		return fmt.Sprintf("%s.readMap(%s, %d, %t)", streamVar, cacheVar, tag, isRequire)
	}
	if vt, ok := t.(*ast.VectorType); ok {
		if g.isByteVector(vt) {
			return fmt.Sprintf("(%s.read(null as ByteArray?, %d, %t) ?: ByteArray(0))", streamVar, tag, isRequire)
		}
		return fmt.Sprintf("(%s.readArray(%s, %d, %t) ?: mutableListOf())", streamVar, cacheVar, tag, isRequire)
	}
	if g.isEnum(ns, t) {
		return fmt.Sprintf("%s.read(0, %d, %t)", streamVar, tag, isRequire)
	}
	if g.isCustomType(t) {
		ktType := g.toKotlinType(ns, t, imp)
		if isRequire {
			return fmt.Sprintf("(%s.read(%s, %d, true) as %s)", streamVar, cacheVar, tag, ktType)
		}
		return fmt.Sprintf("((%s.read(%s, %d, false) as? %s) ?: %s())", streamVar, cacheVar, tag, ktType, ktType)
	}
	if bt, ok := t.(*ast.BuiltinType); ok {
		return fmt.Sprintf("%s.read(%s, %d, %t)", streamVar, g.getBuiltinDefault(bt), tag, isRequire)
	}
	ktType := g.toKotlinType(ns, t, imp)
	return fmt.Sprintf("(%s.read(%s, %d, %t) as %s)", streamVar, cacheVar, tag, isRequire, ktType)
}

func opHasOutParams(op *ast.Operation) bool {
	for _, p := range op.Params {
		if p.IsOut {
			return true
		}
	}
	return false
}

func hasParamName(params []*ast.ParamDecl, name string, includeOut bool) bool {
	for _, p := range params {
		if !includeOut && p.IsOut {
			continue
		}
		if p.Name == name {
			return true
		}
	}
	return false
}

func longLiteral(value string) string {
	value = strings.TrimRight(value, "lL")
	if n, err := strconv.ParseInt(value, 0, 64); err == nil && n == -1<<63 {
		return "kotlin.Long.MIN_VALUE"
	}
	return value + "L"
}
