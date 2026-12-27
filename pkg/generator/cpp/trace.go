package cpp

import (
	"fmt"
	"strings"

	"github.com/TarsCloud/protoc/pkg/ast"
)

// Trace annotations are available only on SDKs with call-chain tracing.
// Deferred responses may run on a different thread, so use the saved key.
func (g *Generator) trace(b *strings.Builder, op *ast.Operation, ns, stage, size, scope, prefix string) {
	if g.noTrace {
		return
	}
	client, server := `""`, "getModuleName()"
	if scope == "proxy" {
		client, server = "tars_moduleName()", "tars_name()"
	}
	b.WriteString("#ifdef TRACE_ANNOTATION_CS\n            {\n")
	if !g.noJSON || scope != "deferred" {
		b.WriteString("                using Trace = tars::ServantProxyThreadData::TraceContext;\n")
	}
	key := "_thread->getTraceKey(Trace::EST_" + stage + ")"
	flag := "_thread->needTraceParam(Trace::EST_" + stage + ", " + size + ")"
	if scope == "deferred" {
		server = "_current->getModuleName()"
		key = "_current->getTraceKey()"
		flag = "tars::ServantProxyThreadData::needTraceParam(Trace::EST_SS, " + key + ", " + size + ")"
		b.WriteString("                if (_current->isTraced() && _current->getServantHandle()) {\n")
	} else {
		b.WriteString("                auto *_thread = tars::ServantProxyThreadData::getData();\n                if (_thread && _thread->_traceCall) {\n")
	}
	if stage == "CS" {
		b.WriteString("                    _thread->newSpan();\n")
	}
	b.WriteString("                    std::string _traceData;\n")
	if !g.noJSON {
		fmt.Fprintf(b, `                    int _traceFlag = %s;
                    if (_traceFlag == Trace::ENP_NORMAL) {
                        tars::JsonValueObjPtr _traceObj = new tars::JsonValueObj();
`, flag)
		add := func(k, v string, t ast.Type) {
			if _, ok := g.isEnum(t, ns); ok {
				v = "(tars::Int32)" + v
			}
			fmt.Fprintf(b, "                        _traceObj->value[%q] = tars::JsonOutput::writeJson(%s);\n", k, v)
		}
		if stage == "CS" || stage == "SR" {
			for _, p := range op.Params {
				if !p.IsOut {
					add(p.Name, p.Name, p.Type)
				}
			}
		} else {
			for _, f := range responseFields(op) {
				key := f.name
				if f.tag == 0 {
					key = ""
				}
				add(key, prefix+f.name, f.typ)
			}
		}
		b.WriteString(`                        _traceData = tars::TC_Json::writeValue(_traceObj);
                    } else if (_traceFlag == Trace::ENP_OVERMAXLEN) {
                        _traceData = "{\"trace_param_over_max_len\":true}";
                    }
`)
	}
	fmt.Fprintf(b, "                    tars::TARS_TRACE(%s, TRACE_ANNOTATION_%s, %s, %s, %q, 0, _traceData, \"\");\n", key, stage, client, server, op.Name)
	b.WriteString("                }\n            }\n#endif\n")
}
