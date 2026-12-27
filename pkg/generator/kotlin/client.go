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

	"github.com/TarsCloud/protoc/pkg/ast"
)

type rpcCacheEntry struct {
	name string
	typ  ast.Type
}

func (g *Generator) renderPrxFile(ns *ast.Namespace, iface *ast.Interface) (string, []byte) {
	prxClass := iface.Name + "Prx"
	proxyClass := prxClass + "Proxy"
	callbackClass := prxClass + "Callback"

	imp := newImportTracker(g.getPackageName(ns), g.localSymbolsFor(ns))
	imp.addRuntime("com.qq.tars.protocol.annotation.Servant")
	imp.addRuntime("com.qq.tars.rpc.protocol.tars.TarsProxyDescriptor")

	if len(iface.Operations) > 0 {
		imp.addRuntime("com.qq.tars.protocol.tars.annotation.TarsCallback")
		imp.addRuntime("com.qq.tars.protocol.tars.annotation.TarsContext")
		imp.addRuntime("java.util.concurrent.CompletableFuture")
		if g.opts.Coroutines {
			imp.addRuntime("java.util.concurrent.CompletionException")
			imp.addRuntime("kotlin.coroutines.resume")
			imp.addRuntime("kotlin.coroutines.resumeWithException")
			imp.addRuntime("kotlin.coroutines.suspendCoroutine")
		}
	}

	var body strings.Builder
	emitKDoc(&body, "", iface, fmt.Sprintf("Client proxy interface for %s.", iface.Name))
	body.WriteString("@Servant\n")
	body.WriteString(fmt.Sprintf("interface %s {\n\n", ktIdent(prxClass)))

	for _, op := range iface.Operations {
		isVoid := g.isVoidType(op.ReturnType)
		retSuffix := ""
		futureType := "Void?"
		if !isVoid {
			ktRet := g.toKotlinType(ns, op.ReturnType, imp)
			retSuffix = ": " + ktRet
			futureType = ktRet
		}

		syncCtxParam := extraParam(op, "ctx", true)
		asyncCbParam := extraParam(op, "callback", false)
		asyncCtxParam := extraParam(op, "ctx", false)

		opIdent := ktIdent(op.Name)
		cbRef := ktIdent(callbackClass)

		// 1. Sync method without context
		emitKDoc(&body, "    ", op, "")
		body.WriteString(fmt.Sprintf("    fun %s(%s)%s\n\n",
			opIdent, g.operationParams(ns, op.Params, nil, true, imp), retSuffix))

		// 2. Sync method with context
		body.WriteString(fmt.Sprintf("    fun %s(%s)%s\n\n",
			opIdent,
			g.operationParams(ns, op.Params, []string{fmt.Sprintf("@TarsContext %s: Map<String, String>?", syncCtxParam)}, true, imp),
			retSuffix))

		// 3. Async callback method without context
		body.WriteString(fmt.Sprintf("    fun async_%s(%s)\n\n",
			op.Name,
			g.operationParamsWithPrefix(ns, []string{fmt.Sprintf("@TarsCallback %s: %s?", asyncCbParam, cbRef)}, op.Params, nil, false, imp)))

		// 4. Async callback method with context
		body.WriteString(fmt.Sprintf("    fun async_%s(%s)\n\n",
			op.Name,
			g.operationParamsWithPrefix(ns,
				[]string{fmt.Sprintf("@TarsCallback %s: %s?", asyncCbParam, cbRef)},
				op.Params,
				[]string{fmt.Sprintf("@TarsContext %s: Map<String, String>?", asyncCtxParam)},
				false, imp)))

		// 5. Promise method without context
		body.WriteString(fmt.Sprintf("    fun promise_%s(%s): CompletableFuture<%s>\n\n",
			op.Name, g.operationParams(ns, op.Params, nil, true, imp), futureType))

		// 6. Promise method with context
		body.WriteString(fmt.Sprintf("    fun promise_%s(%s): CompletableFuture<%s>\n\n",
			op.Name,
			g.operationParams(ns, op.Params, []string{fmt.Sprintf("@TarsContext %s: Map<String, String>?", syncCtxParam)}, true, imp),
			futureType))
	}

	body.WriteString("    companion object {\n")
	body.WriteString("        @JvmField\n")
	body.WriteString(fmt.Sprintf("        val PROXY: TarsProxyDescriptor<%s> =\n", ktIdent(prxClass)))
	body.WriteString(fmt.Sprintf("            TarsProxyDescriptor.of(%s::class.java, ::%s)\n", ktIdent(prxClass), ktIdent(proxyClass)))
	body.WriteString("    }\n")
	body.WriteString("}\n")

	// Optional Kotlin coroutine suspend extension functions backed by promise_<op> (stdlib-only)
	if g.opts.Coroutines && len(iface.Operations) > 0 {
		for _, op := range iface.Operations {
			body.WriteString("\n")
			g.emitCoroutineExtension(&body, ns, prxClass, op, imp)
		}
	}

	return prxClass + ".kt", g.assembleFile(ns, imp, body.String())
}

func (g *Generator) emitCoroutineExtension(sb *strings.Builder, ns *ast.Namespace, prxClass string, op *ast.Operation, imp *importTracker) {
	isVoid := g.isVoidType(op.ReturnType)
	ctxParam := extraParam(op, "ctx", true)

	var paramDecls []string
	var callArgs []string
	for _, p := range op.Params {
		pIdent := ktIdent(p.Name)
		if p.IsOut {
			imp.addRuntime("com.qq.tars.common.support.Holder")
			paramDecls = append(paramDecls, fmt.Sprintf("%s: Holder<%s>", pIdent, g.toKotlinType(ns, p.Type, imp)))
		} else {
			paramDecls = append(paramDecls, fmt.Sprintf("%s: %s", pIdent, g.toKotlinType(ns, p.Type, imp)))
		}
		callArgs = append(callArgs, pIdent)
	}
	paramDecls = append(paramDecls, fmt.Sprintf("%s: Map<String, String>? = null", ctxParam))
	callArgs = append(callArgs, ctxParam)

	emitKDoc(sb, "", op, fmt.Sprintf("Coroutine suspend variant of %s.", op.Name))
	if isVoid {
		sb.WriteString(fmt.Sprintf("suspend fun %s.%sAsync(%s): Unit = suspendCoroutine { _tars_cont ->\n",
			ktIdent(prxClass), op.Name, strings.Join(paramDecls, ", ")))
		sb.WriteString(fmt.Sprintf("    promise_%s(%s).whenComplete { _, _tars_ex ->\n", op.Name, strings.Join(callArgs, ", ")))
		sb.WriteString("        if (_tars_ex != null) {\n")
		sb.WriteString("            val _tars_cause = if (_tars_ex is CompletionException && _tars_ex.cause != null) _tars_ex.cause!! else _tars_ex\n")
		sb.WriteString("            _tars_cont.resumeWithException(_tars_cause)\n")
		sb.WriteString("        } else {\n")
		sb.WriteString("            _tars_cont.resume(Unit)\n")
		sb.WriteString("        }\n")
		sb.WriteString("    }\n")
		sb.WriteString("}\n")
	} else {
		ktRet := g.toKotlinType(ns, op.ReturnType, imp)
		defaultRet := g.getKotlinTypeDefault(ns, op.ReturnType, imp)
		sb.WriteString(fmt.Sprintf("suspend fun %s.%sAsync(%s): %s = suspendCoroutine { _tars_cont ->\n",
			ktIdent(prxClass), op.Name, strings.Join(paramDecls, ", "), ktRet))
		sb.WriteString(fmt.Sprintf("    promise_%s(%s).whenComplete { _tars_res, _tars_ex ->\n", op.Name, strings.Join(callArgs, ", ")))
		sb.WriteString("        if (_tars_ex != null) {\n")
		sb.WriteString("            val _tars_cause = if (_tars_ex is CompletionException && _tars_ex.cause != null) _tars_ex.cause!! else _tars_ex\n")
		sb.WriteString("            _tars_cont.resumeWithException(_tars_cause)\n")
		sb.WriteString("        } else {\n")
		sb.WriteString(fmt.Sprintf("            _tars_cont.resume(_tars_res ?: %s)\n", defaultRet))
		sb.WriteString("        }\n")
		sb.WriteString("    }\n")
		sb.WriteString("}\n")
	}
}

func (g *Generator) renderPrxProxyFile(ns *ast.Namespace, iface *ast.Interface) (string, []byte) {
	prxClass := iface.Name + "Prx"
	proxyClass := prxClass + "Proxy"
	callbackClass := prxClass + "Callback"

	imp := newImportTracker(g.getPackageName(ns), g.localSymbolsFor(ns))
	imp.addRuntime("com.qq.tars.rpc.protocol.tars.AbstractTarsProxy")
	imp.addRuntime("com.qq.tars.rpc.protocol.tars.TarsProxyInvoker")

	if len(iface.Operations) > 0 {
		imp.addRuntime("com.qq.tars.protocol.tars.TarsInputStream")
		imp.addRuntime("java.util.concurrent.CompletableFuture")
		imp.addRuntime("java.util.function.Consumer")
	}

	// Collect static cache prototypes for complex return types & out params
	var caches []rpcCacheEntry
	for opIdx, op := range iface.Operations {
		if !g.isVoidType(op.ReturnType) && g.needsRpcCacheVar(ns, op.ReturnType) {
			caches = append(caches, rpcCacheEntry{
				name: fmt.Sprintf("_tars_cache_%d_r", opIdx),
				typ:  op.ReturnType,
			})
		}
		for pIdx, p := range op.Params {
			if p.IsOut && g.needsRpcCacheVar(ns, p.Type) {
				caches = append(caches, rpcCacheEntry{
					name: fmt.Sprintf("_tars_cache_%d_p%d", opIdx, pIdx+1),
					typ:  p.Type,
				})
			}
		}
	}

	var body strings.Builder
	emitKDoc(&body, "", iface, fmt.Sprintf("Zero-reflection static proxy implementation for %s.", prxClass))
	body.WriteString(fmt.Sprintf("class %s(invoker: TarsProxyInvoker) : AbstractTarsProxy(invoker), %s {\n",
		ktIdent(proxyClass), ktIdent(prxClass)))

	for opIdx, op := range iface.Operations {
		isVoid := g.isVoidType(op.ReturnType)
		retSuffix := ""
		ktRet := "Unit"
		futureType := "Void?"
		if !isVoid {
			ktRet = g.toKotlinType(ns, op.ReturnType, imp)
			retSuffix = ": " + ktRet
			futureType = ktRet
		}

		syncCtx := extraParam(op, "ctx", true)
		asyncCtx := extraParam(op, "ctx", false)
		asyncCb := extraParam(op, "callback", false)
		syncParamDecls := g.proxyParamDecls(ns, op.Params, true, imp)
		syncArgNames := g.proxyArgNames(op.Params, true)
		asyncParamDecls := g.proxyParamDecls(ns, op.Params, false, imp)
		asyncArgNames := g.proxyArgNames(op.Params, false)

		syncCtxExpr := g.proxyCtxExpr(op, true)
		asyncCtxExpr := g.proxyCtxExpr(op, false)

		opIdent := ktIdent(op.Name)
		cbRef := ktIdent(callbackClass)

		// 1. Sync without context
		body.WriteString("\n")
		body.WriteString(fmt.Sprintf("    override fun %s(%s)%s {\n",
			opIdent, strings.Join(syncParamDecls, ", "), retSuffix))
		delegateArgs := append(append([]string(nil), syncArgNames...), "null")
		if isVoid {
			body.WriteString(fmt.Sprintf("        this.%s(%s)\n", opIdent, strings.Join(delegateArgs, ", ")))
		} else {
			body.WriteString(fmt.Sprintf("        return this.%s(%s)\n", opIdent, strings.Join(delegateArgs, ", ")))
		}
		body.WriteString("    }\n\n")

		// 2. Sync with context
		syncWithCtxDecls := append(append([]string(nil), syncParamDecls...), syncCtx+": Map<String, String>?")
		body.WriteString(fmt.Sprintf("    override fun %s(%s)%s {\n",
			opIdent, strings.Join(syncWithCtxDecls, ", "), retSuffix))
		writerExpr := g.emitProxyWriter(&body, op, true, "        ", imp)
		readerExpr := g.emitProxyReader(&body, ns, op, opIdx, futureType, "        ", imp)
		if isVoid {
			body.WriteString(fmt.Sprintf("        this.invoker.invokeSync<Void?>(%s, %s, %s, %s)\n",
				quoteKotlinString(op.Name), writerExpr, readerExpr, syncCtxExpr))
		} else {
			defaultRet := g.getKotlinTypeDefault(ns, op.ReturnType, imp)
			body.WriteString(fmt.Sprintf("        return this.invoker.invokeSync<%s>(%s, %s, %s, %s) ?: %s\n",
				ktRet, quoteKotlinString(op.Name), writerExpr, readerExpr, syncCtxExpr, defaultRet))
		}
		body.WriteString("    }\n\n")

		// 3. Async without context
		asyncDeclsNoCtx := append([]string{fmt.Sprintf("%s: %s?", asyncCb, cbRef)}, asyncParamDecls...)
		body.WriteString(fmt.Sprintf("    override fun async_%s(%s) {\n",
			op.Name, strings.Join(asyncDeclsNoCtx, ", ")))
		asyncDelegateArgs := append([]string{asyncCb}, asyncArgNames...)
		asyncDelegateArgs = append(asyncDelegateArgs, "null")
		body.WriteString(fmt.Sprintf("        this.async_%s(%s)\n", op.Name, strings.Join(asyncDelegateArgs, ", ")))
		body.WriteString("    }\n\n")

		// 4. Async with context
		asyncDeclsWithCtx := append(append([]string(nil), asyncDeclsNoCtx...), asyncCtx+": Map<String, String>?")
		body.WriteString(fmt.Sprintf("    override fun async_%s(%s) {\n",
			op.Name, strings.Join(asyncDeclsWithCtx, ", ")))
		asyncWriterExpr := g.emitProxyWriter(&body, op, false, "        ", imp)
		streamParam := "_tars_is"
		if isVoid && !opHasOutParams(op) {
			streamParam = "_"
		}
		body.WriteString(fmt.Sprintf("        val _tars_onSuccess: Consumer<TarsInputStream>? = if (%s == null) null else Consumer { %s ->\n", asyncCb, streamParam))
		var cbCallArgs []string
		if !isVoid {
			retCache := fmt.Sprintf("_tars_cache_%d_r", opIdx)
			body.WriteString(fmt.Sprintf("            val _tars_ret: %s = %s\n",
				ktRet, g.genStreamReadExpr("_tars_is", ns, op.ReturnType, retCache, 0, false, imp)))
			cbCallArgs = append(cbCallArgs, "_tars_ret")
		}
		for pIdx, p := range op.Params {
			if p.IsOut {
				tag := pIdx + 1
				paramCache := fmt.Sprintf("_tars_cache_%d_p%d", opIdx, tag)
				outVar := fmt.Sprintf("_tars_o%d", tag)
				body.WriteString(fmt.Sprintf("            val %s: %s = %s\n",
					outVar, g.toKotlinType(ns, p.Type, imp),
					g.genStreamReadExpr("_tars_is", ns, p.Type, paramCache, tag, false, imp)))
				cbCallArgs = append(cbCallArgs, outVar)
			}
		}
		body.WriteString(fmt.Sprintf("            %s.callback_%s(%s)\n", asyncCb, op.Name, strings.Join(cbCallArgs, ", ")))
		body.WriteString("        }\n")
		body.WriteString(fmt.Sprintf("        this.invoker.invokeAsync(%s, %s, %s, _tars_onSuccess, %s)\n",
			quoteKotlinString(op.Name), asyncWriterExpr, asyncCb, asyncCtxExpr))
		body.WriteString("    }\n\n")

		// 5. Promise without context
		body.WriteString(fmt.Sprintf("    override fun promise_%s(%s): CompletableFuture<%s> {\n",
			op.Name, strings.Join(syncParamDecls, ", "), futureType))
		body.WriteString(fmt.Sprintf("        return this.promise_%s(%s)\n", op.Name, strings.Join(delegateArgs, ", ")))
		body.WriteString("    }\n\n")

		// 6. Promise with context
		body.WriteString(fmt.Sprintf("    override fun promise_%s(%s): CompletableFuture<%s> {\n",
			op.Name, strings.Join(syncWithCtxDecls, ", "), futureType))
		pWriterExpr := g.emitProxyWriter(&body, op, true, "        ", imp)
		pReaderExpr := g.emitProxyReader(&body, ns, op, opIdx, futureType, "        ", imp)
		body.WriteString(fmt.Sprintf("        return this.invoker.invokePromise<%s>(%s, %s, %s, %s)\n",
			futureType, quoteKotlinString(op.Name), pWriterExpr, pReaderExpr, syncCtxExpr))
		body.WriteString("    }\n")
	}

	if len(caches) > 0 {
		body.WriteString("\n    companion object {\n")
		for _, c := range caches {
			ktType := g.toKotlinType(ns, c.typ, imp)
			cacheExpr := g.genCacheExpr(ns, c.typ, imp)
			body.WriteString(fmt.Sprintf("        private val %s: %s = %s\n", c.name, ktType, cacheExpr))
		}
		body.WriteString("    }\n")
	}

	body.WriteString("}\n")
	return proxyClass + ".kt", g.assembleFile(ns, imp, body.String())
}

func (g *Generator) renderPrxCallbackFile(ns *ast.Namespace, iface *ast.Interface) (string, []byte) {
	callbackClass := iface.Name + "PrxCallback"
	imp := newImportTracker(g.getPackageName(ns), g.localSymbolsFor(ns))
	imp.addRuntime("com.qq.tars.rpc.protocol.tars.support.TarsAbstractCallback")

	var body strings.Builder
	emitKDoc(&body, "", iface, fmt.Sprintf("Asynchronous callback base class for %s.", iface.Name))
	body.WriteString(fmt.Sprintf("abstract class %s : TarsAbstractCallback() {\n", ktIdent(callbackClass)))

	for _, op := range iface.Operations {
		body.WriteString("\n")
		emitKDoc(&body, "    ", op, "")
		outParams := g.callbackOutParams(ns, op, imp)

		if g.isVoidType(op.ReturnType) {
			body.WriteString(fmt.Sprintf("    abstract fun callback_%s(%s)\n", op.Name, outParams))
		} else {
			ktRet := g.toKotlinType(ns, op.ReturnType, imp)
			retParamName := "ret"
			for _, p := range op.Params {
				if p.IsOut && p.Name == "ret" {
					retParamName = "_tars_ret"
					break
				}
			}
			if outParams == "" {
				body.WriteString(fmt.Sprintf("    abstract fun callback_%s(%s: %s)\n", op.Name, retParamName, ktRet))
			} else {
				body.WriteString(fmt.Sprintf("    abstract fun callback_%s(%s: %s, %s)\n", op.Name, retParamName, ktRet, outParams))
			}
		}
	}

	body.WriteString("}\n")
	return callbackClass + ".kt", g.assembleFile(ns, imp, body.String())
}

func (g *Generator) operationParams(ns *ast.Namespace, params []*ast.ParamDecl, afterParams []string, isSync bool, imp *importTracker) string {
	return g.operationParamsWithPrefix(ns, nil, params, afterParams, isSync, imp)
}

func (g *Generator) operationParamsWithPrefix(ns *ast.Namespace, beforeParams []string, params []*ast.ParamDecl, afterParams []string, isSync bool, imp *importTracker) string {
	var parts []string
	parts = append(parts, beforeParams...)

	for _, p := range params {
		if !isSync && p.IsOut {
			continue
		}

		ktType := g.toKotlinType(ns, p.Type, imp)
		var ann string
		if p.IsOut {
			imp.addRuntime("com.qq.tars.common.support.Holder")
			imp.addRuntime("com.qq.tars.protocol.tars.annotation.TarsHolder")
			ann = fmt.Sprintf("@TarsHolder(name = %s) ", quoteKotlinString(p.Name))
			ktType = fmt.Sprintf("Holder<%s>", ktType)
		} else {
			imp.addRuntime("com.qq.tars.protocol.tars.annotation.TarsMethodParameter")
			ann = fmt.Sprintf("@TarsMethodParameter(name = %s) ", quoteKotlinString(p.Name))
			if p.IsRouteKey {
				imp.addRuntime("com.qq.tars.protocol.tars.annotation.TarsRouteKey")
				ann = "@TarsRouteKey " + ann
			}
		}

		parts = append(parts, fmt.Sprintf("%s%s: %s", ann, ktIdent(p.Name), ktType))
	}

	parts = append(parts, afterParams...)
	return strings.Join(parts, ", ")
}

func (g *Generator) callbackOutParams(ns *ast.Namespace, op *ast.Operation, imp *importTracker) string {
	var parts []string
	for _, p := range op.Params {
		if p.IsOut {
			parts = append(parts, fmt.Sprintf("%s: %s", ktIdent(p.Name), g.toKotlinType(ns, p.Type, imp)))
		}
	}
	return strings.Join(parts, ", ")
}

// Keep public parameter names identical across the interface and concrete
// proxy. Context and callback names must also avoid collisions with IDL names.
func extraParam(op *ast.Operation, name string, includeOut bool) string {
	for hasParamName(op.Params, name, includeOut) {
		name = "_tars_" + name
	}
	return name
}

func (g *Generator) proxyParamDecls(ns *ast.Namespace, params []*ast.ParamDecl, includeOut bool, imp *importTracker) []string {
	var decls []string
	for _, p := range params {
		if !includeOut && p.IsOut {
			continue
		}
		varName := ktIdent(p.Name)
		ktType := g.toKotlinType(ns, p.Type, imp)
		if p.IsOut {
			imp.addRuntime("com.qq.tars.common.support.Holder")
			decls = append(decls, fmt.Sprintf("%s: Holder<%s>", varName, ktType))
		} else {
			decls = append(decls, fmt.Sprintf("%s: %s", varName, ktType))
		}
	}
	return decls
}

func (g *Generator) proxyArgNames(params []*ast.ParamDecl, includeOut bool) []string {
	var names []string
	for _, p := range params {
		if !includeOut && p.IsOut {
			continue
		}
		names = append(names, ktIdent(p.Name))
	}
	return names
}

func (g *Generator) proxyCtxExpr(op *ast.Operation, includeOut bool) string {
	ctx := extraParam(op, "ctx", includeOut)
	for _, p := range op.Params {
		if !p.IsRouteKey || (p.IsOut && !includeOut) {
			continue
		}
		key := ktIdent(p.Name)
		if p.IsOut {
			key = fmt.Sprintf("(%s as Holder<*>).value", key)
		}
		return fmt.Sprintf("withRouteKey(%s, %s)", ctx, key)
	}
	return ctx
}

func (g *Generator) emitProxyWriter(sb *strings.Builder, op *ast.Operation, includeOut bool, indent string, imp *importTracker) string {
	hasWrite := false
	for _, p := range op.Params {
		if includeOut || !p.IsOut {
			hasWrite = true
			break
		}
	}
	if !hasWrite {
		return "null"
	}

	imp.addRuntime("com.qq.tars.rpc.protocol.tars.TarsBodyWriter")
	sb.WriteString(fmt.Sprintf("%sval _tars_writer = TarsBodyWriter { _tars_os ->\n", indent))
	for pIdx, p := range op.Params {
		if !includeOut && p.IsOut {
			continue
		}
		tag := pIdx + 1
		varName := ktIdent(p.Name)
		if p.IsOut {
			sb.WriteString(fmt.Sprintf("%s    (%s as Holder<*>).value?.let { _tars_os.write(it, %d) }\n", indent, varName, tag))
		} else {
			sb.WriteString(fmt.Sprintf("%s    _tars_os.write(%s, %d)\n", indent, varName, tag))
		}
	}
	sb.WriteString(fmt.Sprintf("%s}\n", indent))
	return "_tars_writer"
}

func (g *Generator) emitProxyReader(sb *strings.Builder, ns *ast.Namespace, op *ast.Operation, opIdx int, futureType string, indent string, imp *importTracker) string {
	isVoid := g.isVoidType(op.ReturnType)
	hasOut := opHasOutParams(op)
	if isVoid && !hasOut {
		return "null"
	}

	imp.addRuntime("com.qq.tars.rpc.protocol.tars.TarsBodyReader")
	sb.WriteString(fmt.Sprintf("%sval _tars_reader = TarsBodyReader<%s> { _tars_is ->\n", indent, futureType))
	if !isVoid {
		retCache := fmt.Sprintf("_tars_cache_%d_r", opIdx)
		ktRet := g.toKotlinType(ns, op.ReturnType, imp)
		sb.WriteString(fmt.Sprintf("%s    val _tars_ret: %s = %s\n",
			indent, ktRet, g.genStreamReadExpr("_tars_is", ns, op.ReturnType, retCache, 0, false, imp)))
	}
	for pIdx, p := range op.Params {
		if !p.IsOut {
			continue
		}
		tag := pIdx + 1
		varName := ktIdent(p.Name)
		paramCache := fmt.Sprintf("_tars_cache_%d_p%d", opIdx, tag)
		sb.WriteString(fmt.Sprintf("%s    %s.value = %s\n",
			indent, varName, g.genStreamReadExpr("_tars_is", ns, p.Type, paramCache, tag, false, imp)))
	}
	if !isVoid {
		sb.WriteString(fmt.Sprintf("%s    _tars_ret\n", indent))
	} else {
		sb.WriteString(fmt.Sprintf("%s    null\n", indent))
	}
	sb.WriteString(fmt.Sprintf("%s}\n", indent))
	return "_tars_reader"
}
