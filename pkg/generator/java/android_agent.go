package java

import (
	"fmt"
	"strings"

	"github.com/TarsCloud/protoc/pkg/ast"
)

// The legacy TUP agent API uses per-operation result objects, WupOutWrapper
// for synchronous outputs and AsyncWupMethod for both invocation styles.
func (g *androidGenerator) agentSource(ns *ast.Namespace, iface *ast.Interface) string {
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	p(`import java.util.concurrent.Semaphore;
import com.tars.wupagent.api.WupConstants.WUP_ERROR_CODE;
import com.tars.wupagent.api.*;
import com.tars.wup.UniPacket;

public class %[1]sAgent extends WupAgent {
    public %[1]sAgent(String servantName) { super(servantName); }`, iface.Name)
	for _, op := range iface.Operations {
		name := firstUpStr(op.Name)
		ret := "void"
		hasRet := !g.isVoidType(op.ReturnType)
		if hasRet {
			ret = g.typ(ns, op.ReturnType, false)
		}
		var syncArgs, asyncArgs, checks, assign, outputs []string
		var encode, decode strings.Builder
		g.cacheCounter = 0
		p("    public static class %sResult extends WupBaseResult {", name)
		p("        public %sResult() {}", name)
		p("        public %sResult(int code, String message) { super(code, message); }", name)
		property := func(typ, id, cap string) {
			p("        private %s %s;", typ, id)
			p("        public %s get%s() { return %s; }", typ, cap, id)
			p("        public %sResult set%s(%s value) { this.%s = value; return this; }", name, cap, typ, id)
		}
		read := func(cap, key string, t ast.Type) {
			proto := g.prototype(&decode, ns, t)
			fmt.Fprintf(&decode, "            result.set%s(packet.get(%q, %s));\n", cap, key, proto)
		}
		if hasRet {
			property(ret, "ret", "Ret")
			read("Ret", "", op.ReturnType)
		}
		for _, a := range op.Params {
			cap := firstUpStr(a.Name)
			typ := g.typ(ns, a.Type, false)
			id := "in" + cap
			if a.IsOut {
				id = "out" + cap
			}
			property(typ, id, cap)
			if a.IsOut {
				syncArgs = append(syncArgs, "WupOutWrapper<"+g.typ(ns, a.Type, true)+"> "+id)
				outputs = append(outputs, "        "+id+".setOut(method.result.get"+cap+"());")
				read(cap, a.Name, a.Type)
			} else {
				syncArgs = append(syncArgs, typ+" "+id)
				asyncArgs = append(asyncArgs, typ+" "+id)
				if typ == g.typ(ns, a.Type, true) {
					checks = append(checks, id)
				}
				assign = append(assign, "        method.result.set"+cap+"("+id+");")
				fmt.Fprintf(&encode, "            packet.put(%q, result.get%s());\n", a.Name, cap)
			}
		}
		p(`    }
    public interface I%[1]sCallback { void on%[1]sCallback(%[1]sResult result); }
    private static class %[1]sMethod extends AsyncWupMethod {
        final %[1]sResult result = new %[1]sResult();
        final I%[1]sCallback callback;
        final Semaphore done = new Semaphore(0);
        WupException failure;
        %[1]sMethod(String servant, WupOption opt, I%[1]sCallback cb) {
            super(servant, "%[2]s", opt);
            callback = cb;
        }
        @Override protected void fillReqUniPacket(UniPacket packet) {
%[3]s        }
        @Override protected void fillFieldsByUniPacket(UniPacket packet) {
%[4]s        }
        @Override protected void onFinished() {
            result.setRequestId(getRequestId());
            callback.on%[1]sCallback(result);
        }
        @Override protected void onError(int code, String msg) {
            %[1]sResult error = new %[1]sResult(code, msg);
            error.setRequestId(getRequestId());
            callback.on%[1]sCallback(error);
        }
        @Override protected void handleFinished() {
            if (callback == null) done.release();
            else super.handleFinished();
        }
        @Override protected void handleError(int code, String msg) {
            if (callback != null) { super.handleError(code, msg); return; }
            failure = new WupException(code, msg);
            done.release();
        }
    }`, name, op.Name, encode.String(), decode.String())
		validate := func(id string) {
			p("        if (%s == null) throw new IllegalArgumentException(\"%s should not be null\");", id, id)
		}
		asyncArgs = append(asyncArgs, "I"+name+"Callback callback")
		p("    public WupHandle async_%s(%s) throws WupException {", op.Name, strings.Join(asyncArgs, ", "))
		validate("callback")
		for _, id := range checks {
			validate(id)
		}
		p("        %[1]sMethod method = new %[1]sMethod(getServantName(), new WupOption(wupOption), callback);", name)
		for _, line := range assign {
			p("%s", line)
		}
		p("        method.start();\n        return new WupHandle(method);\n    }")
		p("    public %s %s(%s) throws WupException {", ret, op.Name, strings.Join(syncArgs, ", "))
		for _, id := range checks {
			validate(id)
		}
		for _, a := range op.Params {
			if a.IsOut {
				validate("out" + firstUpStr(a.Name))
			}
		}
		p("        %[1]sMethod method = new %[1]sMethod(getServantName(), wupOption, null);", name)
		for _, line := range assign {
			p("%s", line)
		}
		p(`        method.start();
        try { method.done.acquire(); }
        catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new WupException(WUP_ERROR_CODE.WUP_INNER_ERROR, e.getMessage());
        }
        if (method.failure != null) throw method.failure;`)
		for _, line := range outputs {
			p("%s", line)
		}
		if hasRet {
			p("        return method.result.getRet();")
		}
		p("    }")
	}
	p("}")
	return b.String()
}
