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
	"strings"

	"github.com/TarsCloud/protoc/internal/jvm"
	"github.com/TarsCloud/protoc/pkg/ast"
)

func (g *Generator) renderConstFile(ns *ast.Namespace) (string, []byte) {
	constObj := firstUpStr(ns.Name) + "Consts"
	imp := newImportTracker(g.getPackageName(ns), g.localSymbolsFor(ns))

	var body strings.Builder
	emitKDoc(&body, "", ns, fmt.Sprintf("Tars constants for module %s.", ns.Name))
	body.WriteString(fmt.Sprintf("object %s {\n", ktIdent(constObj)))

	for i, c := range ns.Consts {
		if i > 0 {
			body.WriteString("\n")
		}
		emitKDoc(&body, "    ", c, "")
		ktType := g.toKotlinType(ns, c.Type, imp)
		valExpr, isCompileConst := g.formatConstValue(ns, c.Type, c.Value, imp)
		if isCompileConst {
			body.WriteString(fmt.Sprintf("    const val %s: %s = %s\n", ktIdent(c.Name), ktType, valExpr))
		} else {
			body.WriteString("    @JvmField\n")
			body.WriteString(fmt.Sprintf("    val %s: %s = %s\n", ktIdent(c.Name), ktType, valExpr))
		}
	}

	body.WriteString("}\n")
	return constObj + ".kt", g.assembleFile(ns, imp, body.String())
}

func (g *Generator) renderEnumFile(ns *ast.Namespace, e *ast.Enum) (string, []byte) {
	imp := newImportTracker(g.getPackageName(ns), g.localSymbolsFor(ns))
	enumIdent := ktIdent(e.Name)

	var body strings.Builder
	emitKDoc(&body, "", e, fmt.Sprintf("Tars enum %s.", e.Name))
	body.WriteString(fmt.Sprintf("enum class %s(private val value: Int) {\n", enumIdent))

	if len(e.Members) == 0 {
		body.WriteString("    ;\n")
	} else {
		for i, m := range e.Members {
			emitKDoc(&body, "    ", m, "")
			sep := ","
			if i == len(e.Members)-1 {
				sep = ";"
			}
			body.WriteString(fmt.Sprintf("    %s(%d)%s\n", ktIdent(m.Name), m.Value, sep))
		}
	}

	body.WriteString("\n")
	body.WriteString("    fun value(): Int = value\n\n")
	body.WriteString("    override fun toString(): String = \"$name:$value\"\n\n")
	body.WriteString("    companion object {\n")
	body.WriteString("        @JvmStatic\n")
	body.WriteString(fmt.Sprintf("        fun convert(v: Int): %s? = values().firstOrNull { it.value == v }\n\n", enumIdent))
	body.WriteString("        @JvmStatic\n")
	body.WriteString(fmt.Sprintf("        fun convert(name: String): %s? = values().firstOrNull { it.name == name }\n", enumIdent))
	body.WriteString("    }\n")
	body.WriteString("}\n")

	return e.Name + ".kt", g.assembleFile(ns, imp, body.String())
}

func (g *Generator) renderStructFile(ns *ast.Namespace, s *ast.Struct) (string, []byte) {
	imp := newImportTracker(g.getPackageName(ns), g.localSymbolsFor(ns))
	imp.addRuntime("com.qq.tars.protocol.tars.TarsInputStream")
	imp.addRuntime("com.qq.tars.protocol.tars.TarsOutputStream")
	imp.addRuntime("com.qq.tars.protocol.tars.TarsStructBase")
	imp.addRuntime("com.qq.tars.protocol.tars.annotation.TarsStruct")
	imp.addRuntime("com.qq.tars.protocol.util.TarsDisplayer")
	if len(s.Fields) > 0 {
		imp.addRuntime("com.qq.tars.protocol.tars.annotation.TarsStructProperty")
		imp.addRuntime("com.qq.tars.protocol.util.TarsUtil")
	} else if len(s.Keys) > 0 {
		imp.addRuntime("com.qq.tars.protocol.util.TarsUtil")
	}

	structIdent := ktIdent(s.Name)
	fieldByName := make(map[string]*ast.Field, len(s.Fields))
	for _, f := range s.Fields {
		fieldByName[f.Name] = f
	}

	var body strings.Builder
	emitKDoc(&body, "", s, fmt.Sprintf("Tars struct %s.", s.Name))
	body.WriteString("@TarsStruct\n")

	supers := "TarsStructBase()"
	if len(s.Keys) > 0 {
		supers = fmt.Sprintf("TarsStructBase(), Comparable<%s>", structIdent)
	}

	dataClass := len(s.Fields) > 0 && jvm.FitsConstructor(s, true)
	if dataClass {
		body.WriteString(fmt.Sprintf("data class %s @JvmOverloads constructor(\n", structIdent))
	} else {
		body.WriteString(fmt.Sprintf("class %s : %s {\n\n", structIdent, supers))
	}
	for i, f := range s.Fields {
		emitKDoc(&body, "    ", f, "")
		ktFieldType := g.toKotlinFieldType(ns, f, imp)
		defaultExpr := g.getKotlinFieldDefault(ns, f, imp)
		body.WriteString(fmt.Sprintf("    @field:TarsStructProperty(order = %d, isRequire = %t)\n", f.Tag, f.IsRequired))
		comma := ","
		if !dataClass || i == len(s.Fields)-1 {
			comma = ""
		}
		body.WriteString(fmt.Sprintf("    var %s: %s = %s%s\n", ktIdent(f.Name), ktFieldType, defaultExpr, comma))
	}
	if dataClass {
		body.WriteString(fmt.Sprintf(") : %s {\n\n", supers))
	}

	// newInit() for zero-reflection instantiation
	body.WriteString(fmt.Sprintf("    override fun newInit(): TarsStructBase = %s()\n\n", structIdent))

	// writeTo()
	body.WriteString("    override fun writeTo(_os: TarsOutputStream) {\n")
	for _, f := range s.WireFields() {
		g.emitStructFieldWrite(&body, ns, f, imp)
	}
	body.WriteString("    }\n\n")

	// readFrom()
	body.WriteString("    override fun readFrom(_is: TarsInputStream) {\n")
	for _, f := range s.WireFields() {
		g.emitStructFieldRead(&body, ns, f, imp)
	}
	body.WriteString("    }\n\n")

	// display()
	body.WriteString("    override fun display(_sb: StringBuilder, _level: Int) {\n")
	body.WriteString("        val _ds = TarsDisplayer(_sb, _level)\n")
	for _, f := range s.Fields {
		body.WriteString(fmt.Sprintf("        _ds.display(this.%s, %s)\n", ktIdent(f.Name), quoteKotlinString(f.Name)))
	}
	body.WriteString("    }\n\n")

	// displaySimple()
	body.WriteString("    override fun displaySimple(_sb: StringBuilder, _level: Int) {\n")
	body.WriteString("        val _ds = TarsDisplayer(_sb, _level)\n")
	for i, f := range s.Fields {
		sep := i < len(s.Fields)-1
		body.WriteString(fmt.Sprintf("        _ds.displaySimple(this.%s, %t)\n", ktIdent(f.Name), sep))
	}
	body.WriteString("    }\n\n")

	// compareTo() when key[...] is declared
	if len(s.Keys) > 0 {
		body.WriteString(fmt.Sprintf("    override fun compareTo(other: %s): Int {\n", structIdent))
		for idx, k := range s.Keys {
			kIdent := ktIdent(k)
			cVar := fmt.Sprintf("_c%d", idx)
			if f := fieldByName[k]; f != nil && g.isOptionalStructField(ns, f) {
				body.WriteString(fmt.Sprintf("        val _l%d = this.%s\n", idx, kIdent))
				body.WriteString(fmt.Sprintf("        val _r%d = other.%s\n", idx, kIdent))
				body.WriteString(fmt.Sprintf("        val %s = when {\n", cVar))
				body.WriteString(fmt.Sprintf("            _l%d === _r%d -> 0\n", idx, idx))
				body.WriteString(fmt.Sprintf("            _l%d == null -> -1\n", idx))
				body.WriteString(fmt.Sprintf("            _r%d == null -> 1\n", idx))
				body.WriteString(fmt.Sprintf("            else -> TarsUtil.compareTo(_l%d, _r%d)\n", idx, idx))
				body.WriteString("        }\n")
				body.WriteString(fmt.Sprintf("        if (%s != 0) return %s\n", cVar, cVar))
			} else {
				body.WriteString(fmt.Sprintf("        val %s = TarsUtil.compareTo(this.%s, other.%s)\n", cVar, kIdent, kIdent))
				body.WriteString(fmt.Sprintf("        if (%s != 0) return %s\n", cVar, cVar))
			}
		}
		body.WriteString("        return 0\n")
		body.WriteString("    }\n\n")
	}

	// equals() using TarsUtil (deep ByteArray equality + key[...] semantics)
	body.WriteString("    override fun equals(other: Any?): kotlin.Boolean {\n")
	body.WriteString("        if (this === other) return true\n")
	body.WriteString(fmt.Sprintf("        if (other !is %s) return false\n", structIdent))
	eqTargets := g.equalityFieldNames(s)
	if len(eqTargets) == 0 {
		body.WriteString("        return true\n")
	} else {
		body.WriteString("        return ")
		for i, name := range eqTargets {
			ident := ktIdent(name)
			if i == 0 {
				body.WriteString(fmt.Sprintf("TarsUtil.equals(this.%s, other.%s)", ident, ident))
			} else {
				body.WriteString(fmt.Sprintf(" &&\n            TarsUtil.equals(this.%s, other.%s)", ident, ident))
			}
		}
		body.WriteString("\n")
	}
	body.WriteString("    }\n\n")

	// hashCode() using TarsUtil (deep ByteArray hashing + key[...] semantics)
	body.WriteString("    override fun hashCode(): Int {\n")
	if len(eqTargets) == 0 {
		body.WriteString("        return 1\n")
	} else {
		body.WriteString("        var result = 1\n")
		for _, name := range eqTargets {
			ident := ktIdent(name)
			body.WriteString(fmt.Sprintf("        result = 31 * result + TarsUtil.hashCode(this.%s)\n", ident))
		}
		body.WriteString("        return result\n")
	}
	body.WriteString("    }\n\n")

	// toString()
	body.WriteString("    override fun toString(): String {\n")
	body.WriteString(fmt.Sprintf("        val sb = StringBuilder(%s)\n", quoteKotlinString(s.Name+"(")))
	for i, f := range s.Fields {
		if i > 0 {
			body.WriteString("        sb.append(\", \")\n")
		}
		body.WriteString(fmt.Sprintf("        sb.append(%s)\n", quoteKotlinString(f.Name+"=")))
		if vt, ok := f.Type.(*ast.VectorType); ok && g.isByteVector(vt) {
			body.WriteString(fmt.Sprintf("        sb.append(this.%s.contentToString())\n", ktIdent(f.Name)))
		} else {
			body.WriteString(fmt.Sprintf("        sb.append(this.%s)\n", ktIdent(f.Name)))
		}
	}
	body.WriteString("        sb.append(\")\")\n")
	body.WriteString("        return sb.toString()\n")
	body.WriteString("    }\n")

	// companion object cache prototypes for complex fields
	var cacheFields []*ast.Field
	for _, f := range s.Fields {
		if g.needsStructCacheVar(ns, f.Type) {
			cacheFields = append(cacheFields, f)
		}
	}
	if len(cacheFields) > 0 {
		body.WriteString("\n    companion object {\n")
		for _, f := range cacheFields {
			ktType := g.toKotlinType(ns, f.Type, imp)
			cacheExpr := g.genCacheExpr(ns, f.Type, imp)
			body.WriteString(fmt.Sprintf("        private val cache_%s: %s = %s\n", f.Name, ktType, cacheExpr))
		}
		body.WriteString("    }\n")
	}

	body.WriteString("}\n")
	return s.Name + ".kt", g.assembleFile(ns, imp, body.String())
}

func (g *Generator) equalityFieldNames(s *ast.Struct) []string {
	if len(s.Keys) > 0 {
		return s.Keys
	}
	names := make([]string, 0, len(s.Fields))
	for _, f := range s.Fields {
		names = append(names, f.Name)
	}
	return names
}

func (g *Generator) emitStructFieldWrite(sb *strings.Builder, ns *ast.Namespace, f *ast.Field, imp *importTracker) {
	prop := "this." + ktIdent(f.Name)
	if _, ok := f.Type.(*ast.MapType); ok {
		sb.WriteString(fmt.Sprintf("        _os.writeHead(TarsStructBase.MAP, %d)\n", f.Tag))
		sb.WriteString(fmt.Sprintf("        _os.write(%s.size, 0)\n", prop))
		sb.WriteString(fmt.Sprintf("        for ((_k, _v) in %s) {\n", prop))
		sb.WriteString("            _os.write(_k, 0)\n")
		sb.WriteString("            _os.write(_v, 1)\n")
		sb.WriteString("        }\n")
		return
	}
	if vt, ok := f.Type.(*ast.VectorType); ok && !g.isByteVector(vt) {
		sb.WriteString(fmt.Sprintf("        _os.writeHead(TarsStructBase.LIST, %d)\n", f.Tag))
		sb.WriteString(fmt.Sprintf("        _os.write(%s.size, 0)\n", prop))
		sb.WriteString(fmt.Sprintf("        for (_e in %s) {\n", prop))
		sb.WriteString("            _os.write(_e, 0)\n")
		sb.WriteString("        }\n")
		return
	}
	if g.isOptionalStructField(ns, f) {
		sb.WriteString(fmt.Sprintf("        %s?.let { _os.write(it, %d) }\n", prop, f.Tag))
		return
	}
	if !f.IsRequired {
		if _, vector := f.Type.(*ast.VectorType); !vector {
			fmt.Fprintf(sb, "        if (%s != %s) _os.write(%s, %d)\n", prop, g.getKotlinFieldDefault(ns, f, imp), prop, f.Tag)
			return
		}
	}
	sb.WriteString(fmt.Sprintf("        _os.write(%s, %d)\n", prop, f.Tag))
}

func (g *Generator) emitStructFieldRead(sb *strings.Builder, ns *ast.Namespace, f *ast.Field, imp *importTracker) {
	prop := "this." + ktIdent(f.Name)
	cacheName := "cache_" + f.Name

	if g.isStringMapType(f.Type) {
		if f.IsRequired {
			sb.WriteString(fmt.Sprintf("        %s = _is.readStringMap(%d, true)\n", prop, f.Tag))
		} else {
			sb.WriteString(fmt.Sprintf("        if (_is.skipToTag(%d)) {\n", f.Tag))
			sb.WriteString(fmt.Sprintf("            %s = _is.readStringMap(%d, false)\n", prop, f.Tag))
			sb.WriteString("        }\n")
		}
		return
	}
	if g.isMapType(f.Type) {
		if f.IsRequired {
			sb.WriteString(fmt.Sprintf("        %s = _is.readMap(%s, %d, true)\n", prop, cacheName, f.Tag))
		} else {
			sb.WriteString(fmt.Sprintf("        if (_is.skipToTag(%d)) {\n", f.Tag))
			sb.WriteString(fmt.Sprintf("            %s = _is.readMap(%s, %d, false)\n", prop, cacheName, f.Tag))
			sb.WriteString("        }\n")
		}
		return
	}
	if vt, ok := f.Type.(*ast.VectorType); ok {
		if g.isByteVector(vt) {
			if f.IsRequired {
				fallback := g.getKotlinTypeDefault(ns, vt, imp)
				sb.WriteString(fmt.Sprintf("        %s = _is.read(%s, %d, true) ?: %s\n", prop, cacheName, f.Tag, fallback))
			} else {
				sb.WriteString(fmt.Sprintf("        _is.read(%s, %d, false)?.let { %s = it }\n", cacheName, f.Tag, prop))
			}
			return
		}
		if f.IsRequired {
			sb.WriteString(fmt.Sprintf("        %s = _is.readArray(%s, %d, true) ?: mutableListOf()\n", prop, cacheName, f.Tag))
		} else {
			sb.WriteString(fmt.Sprintf("        _is.readArray(%s, %d, false)?.let { %s = it }\n", cacheName, f.Tag, prop))
		}
		return
	}
	if g.isOptionalStructField(ns, f) {
		ktType := g.toKotlinType(ns, f.Type, imp)
		sb.WriteString(fmt.Sprintf("        if (_is.skipToTag(%d)) {\n", f.Tag))
		sb.WriteString(fmt.Sprintf("            %s = _is.read(%s, %d, false) as? %s\n", prop, cacheName, f.Tag, ktType))
		sb.WriteString("        }\n")
		return
	}
	if g.isStructType(ns, f.Type) {
		ktType := g.toKotlinType(ns, f.Type, imp)
		sb.WriteString(fmt.Sprintf("        %s = _is.read(%s, %d, true) as %s\n", prop, cacheName, f.Tag, ktType))
		return
	}
	// Primitives, enums, and String
	fallback := prop
	if !f.IsRequired {
		fallback = g.getKotlinFieldDefault(ns, f, imp)
	}
	sb.WriteString(fmt.Sprintf("        %s = _is.read(%s, %d, %t)\n", prop, fallback, f.Tag, f.IsRequired))
}
