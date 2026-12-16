package java

import (
	"fmt"
	"strings"

	"github.com/TarsCloud/protoc/pkg/ast"
)

// Keep the Android model mappings (arrays, compact enums, case-sensitive
// namespaces), reusing the Java proxy writer and TARS parameter numbering.
func (g *androidGenerator) clientProxy(ns *ast.Namespace, iface *ast.Interface) string {
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	p("import com.qq.tars.android.TarsClient;")
	p("import com.qq.tars.common.support.Holder;")
	p("import com.qq.tars.rpc.protocol.tars.TarsBodyWriter;")
	p("import com.qq.tars.rpc.protocol.tars.TarsBodyReader;")
	p("import java.util.concurrent.Future;\n")
	p("@SuppressWarnings(\"unchecked\")")
	p("public final class %sPrx {", iface.Name)
	p("    private final TarsClient client;")
	p("    public %sPrx(TarsClient client) { this.client = client; }", iface.Name)
	for _, op := range iface.Operations {
		var params, args []string
		for i, param := range op.Params {
			name := fmt.Sprintf("_tars_p%d", i+1)
			typ := g.typ(ns, param.Type, false)
			if param.IsOut {
				typ = "Holder<" + g.typ(ns, param.Type, true) + ">"
			}
			params = append(params, typ+" "+name)
			args = append(args, name)
		}
		decl := strings.Join(params, ", ")
		withContext := strings.Join(append(params, "java.util.Map<String, String> _tars_ctx"), ", ")
		call := strings.Join(append(args, "null"), ", ")
		callCtx := strings.Join(append(args, "_tars_ctx"), ", ")
		ret, boxed, prefix := "void", "Void", ""
		if !g.isVoidType(op.ReturnType) {
			ret, boxed, prefix = g.typ(ns, op.ReturnType, false), g.typ(ns, op.ReturnType, true), "return "
		}
		p("\n    public %s %s(%s) {", ret, op.Name, decl)
		p("        %s%s(%s);", prefix, op.Name, call)
		p("    }")
		p("    public %s %s(%s) {", ret, op.Name, withContext)
		p("        %sclient.await(async_%s(%s));", prefix, op.Name, callCtx)
		p("    }")
		p("    public Future<%s> async_%s(%s) {", boxed, op.Name, decl)
		p("        return async_%s(%s);", op.Name, call)
		p("    }")
		p("    public Future<%s> async_%s(%s) {", boxed, op.Name, withContext)
		writer := g.emitProxyWriter(&b, op, true, "        ")
		reader := "null"
		if ret != "void" || opHasOutParams(op) {
			reader = "_tars_reader"
			p("        TarsBodyReader<%s> _tars_reader = _in -> {", boxed)
			g.cacheCounter = 0
			read := func(t ast.Type, tag int) string {
				var init strings.Builder
				prototype := g.prototype(&init, ns, t)
				b.WriteString(strings.ReplaceAll(init.String(), "        ", "            "))
				return fmt.Sprintf("(%s) _in.read(%s, %d, true)", g.typ(ns, t, false), prototype, tag)
			}
			result := "null"
			if ret != "void" {
				result = "_ret"
				p("            %s _ret = %s;", ret, read(op.ReturnType, 0))
			}
			for i, param := range op.Params {
				if param.IsOut {
					p("            if (_tars_p%d != null) _tars_p%d.value = %s;", i+1, i+1, read(param.Type, i+1))
				}
			}
			p("            return %s;", result)
			p("        };")
		}
		p("        return client.invokeAsync(%q, %s, %s, _tars_ctx);", op.Name, writer, reader)
		p("    }")
		if ret == "void" && !opHasOutParams(op) {
			p("    public Future<Void> oneway_%s(%s) {", op.Name, decl)
			writer = g.emitProxyWriter(&b, op, true, "        ")
			p("        return client.invokeOneway(%q, %s, null);", op.Name, writer)
			p("    }")
		}
	}
	p("}")
	return b.String()
}
