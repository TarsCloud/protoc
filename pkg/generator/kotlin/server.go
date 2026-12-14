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

	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/ast"
)

func (g *Generator) renderServantFile(ns *ast.Namespace, iface *ast.Interface) (string, []byte) {
	servantClass := iface.Name + "Servant"
	dispatcherClass := servantClass + "Dispatcher"

	imp := newImportTracker(g.getPackageName(ns), g.localSymbolsFor(ns))
	imp.addRuntime("com.qq.tars.protocol.annotation.Servant")
	imp.addRuntime("com.qq.tars.rpc.protocol.tars.TarsDispatchableServant")
	imp.addRuntime("com.qq.tars.rpc.protocol.tars.TarsServantDispatcher")

	servantIdent := ktIdent(servantClass)
	dispatcherIdent := ktIdent(dispatcherClass)

	var body strings.Builder
	emitKDoc(&body, "", iface, fmt.Sprintf("Server servant interface for %s.", iface.Name))
	body.WriteString("@Servant\n")
	body.WriteString(fmt.Sprintf("interface %s : TarsDispatchableServant {\n\n", servantIdent))

	body.WriteString(fmt.Sprintf("    override fun _tarsDispatcher(): TarsServantDispatcher<%s> =\n", servantIdent))
	body.WriteString(fmt.Sprintf("        %s(this)\n\n", dispatcherIdent))

	body.WriteString(fmt.Sprintf("    override fun _tarsDispatcher(target: Any?): TarsServantDispatcher<%s> =\n", servantIdent))
	body.WriteString(fmt.Sprintf("        %s(target as %s)\n", dispatcherIdent, servantIdent))

	for _, op := range iface.Operations {
		body.WriteString("\n")
		emitKDoc(&body, "    ", op, "")
		retSuffix := ""
		if !g.isVoidType(op.ReturnType) {
			retSuffix = ": " + g.toKotlinType(ns, op.ReturnType, imp)
		}
		body.WriteString(fmt.Sprintf("    fun %s(%s)%s\n",
			ktIdent(op.Name), g.operationParams(ns, op.Params, nil, true, imp), retSuffix))
	}

	body.WriteString("}\n")
	return servantClass + ".kt", g.assembleFile(ns, imp, body.String())
}

func (g *Generator) renderServantDispatcherFile(ns *ast.Namespace, iface *ast.Interface) (string, []byte) {
	servantClass := iface.Name + "Servant"
	dispatcherClass := servantClass + "Dispatcher"

	imp := newImportTracker(g.getPackageName(ns), g.localSymbolsFor(ns))
	imp.addRuntime("com.qq.tars.protocol.tars.TarsInputStream")
	imp.addRuntime("com.qq.tars.rpc.protocol.tars.TarsBodyWriter")
	imp.addRuntime("com.qq.tars.rpc.protocol.tars.TarsServantDispatcher")
	imp.addRuntime("com.qq.tars.rpc.protocol.tars.TarsServantRequest")
	imp.addRuntime("com.qq.tars.rpc.protocol.tars.TarsServantResponse")
	imp.addRuntime("java.nio.charset.Charset")

	servantIdent := ktIdent(servantClass)
	dispatcherIdent := ktIdent(dispatcherClass)

	// Collect static cache vars for complex parameter types across all operations
	var caches []rpcCacheEntry
	anyOpHasParams := false
	for opIdx, op := range iface.Operations {
		if len(op.Params) > 0 {
			anyOpHasParams = true
		}
		for pIdx, p := range op.Params {
			if g.needsRpcCacheVar(ns, p.Type) {
				caches = append(caches, rpcCacheEntry{
					name: fmt.Sprintf("_tars_cache_%d_p%d", opIdx, pIdx+1),
					typ:  p.Type,
				})
			}
		}
	}

	var body strings.Builder
	emitKDoc(&body, "", iface, fmt.Sprintf("Zero-reflection static request dispatcher for %s.", servantClass))
	body.WriteString(fmt.Sprintf("class %s(\n", dispatcherIdent))
	body.WriteString(fmt.Sprintf("    private val _tars_impl: %s\n", servantIdent))
	body.WriteString(fmt.Sprintf(") : TarsServantDispatcher<%s> {\n\n", servantIdent))

	body.WriteString(fmt.Sprintf("    override fun apiClass(): Class<%s> = %s::class.java\n\n", servantIdent, servantIdent))
	body.WriteString(fmt.Sprintf("    override fun servantImpl(): %s = _tars_impl\n\n", servantIdent))

	body.WriteString("    @Throws(Throwable::class)\n")
	body.WriteString("    override fun dispatch(\n")
	body.WriteString("        _tars_req: TarsServantRequest,\n")
	body.WriteString("        _tars_bodyIn: TarsInputStream?,\n")
	body.WriteString("        _tars_resp: TarsServantResponse?,\n")
	body.WriteString("        _tars_charset: Charset?\n")
	body.WriteString("    ): TarsBodyWriter? {\n")
	body.WriteString("        if (_tars_bodyIn != null && _tars_charset != null) {\n")
	body.WriteString("            _tars_bodyIn.setServerEncoding(_tars_charset)\n")
	body.WriteString("        }\n")
	body.WriteString("        val _tars_func = _tars_req.getFunctionName() ?: return TarsServantDispatcher.NO_FUNC\n")
	body.WriteString("        return when (_tars_func) {\n")

	for opIdx, op := range iface.Operations {
		isVoid := g.isVoidType(op.ReturnType)
		hasOut := opHasOutParams(op)

		body.WriteString(fmt.Sprintf("            %s -> {\n", quoteKotlinString(op.Name)))

		if len(op.Params) > 0 {
			body.WriteString("                val _tars_is = _tars_bodyIn ?: TarsInputStream(_TARS_EMPTY_BYTES).also {\n")
			body.WriteString("                    if (_tars_charset != null) {\n")
			body.WriteString("                        it.setServerEncoding(_tars_charset)\n")
			body.WriteString("                    }\n")
			body.WriteString("                }\n")
		}

		var callArgs []string
		var routeKeyExpr string
		for pIdx, p := range op.Params {
			tag := pIdx + 1
			varName := fmt.Sprintf("_tars_p%d", tag)
			cacheName := fmt.Sprintf("_tars_cache_%d_p%d", opIdx, tag)
			readExpr := g.genStreamReadExpr("_tars_is", ns, p.Type, cacheName, tag, false, imp)
			ktType := g.toKotlinType(ns, p.Type, imp)

			if p.IsOut {
				imp.addRuntime("com.qq.tars.common.support.Holder")
				body.WriteString(fmt.Sprintf("                val %s: Holder<%s> = Holder(%s)\n", varName, ktType, readExpr))
				if p.IsRouteKey && routeKeyExpr == "" {
					routeKeyExpr = fmt.Sprintf("(%s as Holder<*>).value", varName)
				}
			} else {
				body.WriteString(fmt.Sprintf("                val %s: %s = %s\n", varName, ktType, readExpr))
				if p.IsRouteKey && routeKeyExpr == "" {
					routeKeyExpr = varName
				}
			}
			callArgs = append(callArgs, varName)
		}

		if routeKeyExpr != "" {
			body.WriteString(fmt.Sprintf("                _tars_req.notifyRouteKey(%s)\n", routeKeyExpr))
		}

		opIdent := ktIdent(op.Name)
		if isVoid {
			body.WriteString(fmt.Sprintf("                _tars_impl.%s(%s)\n", opIdent, strings.Join(callArgs, ", ")))
		} else {
			retKtType := g.toKotlinType(ns, op.ReturnType, imp)
			body.WriteString(fmt.Sprintf("                val _tars_ret: %s = _tars_impl.%s(%s)\n",
				retKtType, opIdent, strings.Join(callArgs, ", ")))
		}

		body.WriteString("                if (_tars_resp != null && _tars_resp.isAsyncMode()) {\n")
		body.WriteString("                    return null\n")
		body.WriteString("                }\n")

		if isVoid && !hasOut {
			body.WriteString("                null\n")
		} else {
			body.WriteString("                TarsBodyWriter { _tars_os ->\n")
			if !isVoid {
				body.WriteString("                    _tars_os.write(_tars_ret, 0)\n")
			}
			for pIdx, p := range op.Params {
				if p.IsOut {
					tag := pIdx + 1
					varName := fmt.Sprintf("_tars_p%d", tag)
					body.WriteString(fmt.Sprintf("                    (%s as Holder<*>).value?.let { _tars_os.write(it, %d) }\n", varName, tag))
				}
			}
			body.WriteString("                }\n")
		}

		body.WriteString("            }\n")
	}

	body.WriteString("            else -> TarsServantDispatcher.NO_FUNC\n")
	body.WriteString("        }\n")
	body.WriteString("    }\n")

	if anyOpHasParams || len(caches) > 0 {
		body.WriteString("\n    companion object {\n")
		if anyOpHasParams {
			body.WriteString("        private val _TARS_EMPTY_BYTES = ByteArray(0)\n")
		}
		for _, c := range caches {
			ktType := g.toKotlinType(ns, c.typ, imp)
			cacheExpr := g.genCacheExpr(ns, c.typ, imp)
			body.WriteString(fmt.Sprintf("        private val %s: %s = %s\n", c.name, ktType, cacheExpr))
		}
		body.WriteString("    }\n")
	}

	body.WriteString("}\n")
	return dispatcherClass + ".kt", g.assembleFile(ns, imp, body.String())
}
