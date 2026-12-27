package cpp

import (
	"fmt"
	"strings"

	"github.com/TarsCloud/protoc/pkg/ast"
)

// Return values use tag zero. Out parameters retain their original wire tags,
// including any gaps left by input-only parameters.
type responseField struct {
	name string
	typ  ast.Type
	tag  int
}

func responseFields(op *ast.Operation) []responseField {
	var fields []responseField
	if !isVoidCpp(op.ReturnType) {
		fields = append(fields, responseField{"_ret", op.ReturnType, 0})
	}
	for i, p := range op.Params {
		if p.IsOut {
			fields = append(fields, responseField{p.Name, p.Type, i + 1})
		}
	}
	return fields
}

func (g *Generator) callbackMethods(b *strings.Builder, op *ast.Operation, ns string, promise bool, handle string) {
	name := op.Name
	fields := responseFields(op)
	if promise {
		fmt.Fprintf(b, "        struct Promise%s : virtual public tars::TC_HandleBase {\n", name)
		for _, f := range fields {
			fmt.Fprintf(b, "            %s %s{};\n", g.toCppTypeWithNs(f.typ, ns), f.name)
		}
		b.WriteString("            std::map<std::string, std::string> _mRspContext;\n        };\n")
		fmt.Fprintf(b, "        typedef %s<Promise%s> Promise%sPtr;\n", handle, name, name)
		return
	}
	var args, refs, moves []string
	for _, f := range fields {
		typ := g.toCppTypeWithNs(f.typ, ns)
		args = append(args, f.name)
		if g.isSimpleCppType(f.typ, ns) {
			refs = append(refs, typ+" "+f.name)
			moves = append(moves, typ+" "+f.name)
		} else {
			refs = append(refs, "const "+typ+" &"+f.name)
			moves = append(moves, typ+" &&"+f.name)
		}
	}
	ref, move := strings.Join(refs, ", "), strings.Join(moves, ", ")
	fmt.Fprintf(b, "        virtual void callback_%s(%s) { throw std::runtime_error(\"callback_%s not overridden\"); }\n", name, ref, name)
	if move != ref {
		fmt.Fprintf(b, "        virtual void callback_%s(%s) { callback_%s(%s); }\n", name, move, name, strings.Join(args, ", "))
	}
	fmt.Fprintf(b, "        virtual void callback_%s_exception(tars::Int32) { throw std::runtime_error(\"callback_%s_exception not overridden\"); }\n", name, name)
}

func (g *Generator) callbackCase(b *strings.Builder, op *ast.Operation, ns string, promise bool) {
	fmt.Fprintf(b, `            if (_func == %q) {
                if (_rsp.iRet != tars::TARSSERVERSUCCESS) {
                    callback_%s_exception(_rsp.iRet);
                    return _rsp.iRet;
                }
`, op.Name, op.Name)
	fields := responseFields(op)
	prefix := ""
	var args []string
	if promise {
		fmt.Fprintf(b, "                Promise%sPtr _result(new Promise%s());\n", op.Name, op.Name)
		prefix = "_result->"
		args = append(args, "_result")
	} else {
		for _, f := range fields {
			fmt.Fprintf(b, "                %s %s{};\n", g.toCppTypeWithNs(f.typ, ns), f.name)
			arg := f.name
			if !g.isSimpleCppType(f.typ, ns) {
				arg = "std::move(" + arg + ")"
			}
			args = append(args, arg)
		}
	}
	if len(fields) > 0 {
		b.WriteString(`                try {
                    tars::TarsInputStream<tars::BufferReader> _is;
                    _is.setBuffer(_rsp.sBuffer);
`)
		for _, f := range fields {
			g.emitCppReadParam(b, "                    ", prefix+f.name, f.typ, f.tag, true, ns)
		}
		fmt.Fprintf(b, `                } catch (...) {
                    callback_%s_exception(tars::TARSCLIENTDECODEERR);
                    return tars::TARSCLIENTDECODEERR;
                }
`, op.Name)
	}
	g.trace(b, op, ns, "CR", "_rsp.sBuffer.size()", "callback", prefix)
	if promise {
		b.WriteString("                _result->_mRspContext = _rsp.context;\n")
	} else {
		b.WriteString("                ResponseScope _scope(*this, _rsp.context);\n")
	}
	fmt.Fprintf(b, `                callback_%s(%s);
                return tars::TARSSERVERSUCCESS;
            }
`, op.Name, strings.Join(args, ", "))
}

func (g *Generator) generateCallbacks(b *strings.Builder, iface *ast.Interface, ns string) {
	base := iface.Name + "PrxCallback"
	handle := base + "Handle"
	// Python builds use std::shared_ptr for callbacks, while proxies stay intrusive.
	fmt.Fprintf(b, `#ifdef TARS_STD_SHARED_PTR
    template<class T> using %[1]s = std::shared_ptr<T>;
#else
    template<class T> using %[1]s = tars::TC_AutoPtr<T>;
#endif
`, handle)
	fmt.Fprintf(b, `    template<class Message>
    class %sPushCallback : public tars::ServantProxyCallback {
    public:
        virtual void onPush(const Message& message) = 0;
        int onDispatch(tars::ReqMessagePtr msg) override {
            const auto &rsp = *msg->response;
            if (rsp.iRequestId != 0 || rsp.iRet != 0 || rsp.sResultDesc == "_reconnect_")
                return tars::TARSSERVERNOFUNCERR;
            Message value;
            try {
                tars::TarsInputStream<tars::BufferReader> in;
                in.setBuffer(rsp.sBuffer);
                value.readFrom(in);
            } catch (const tars::TarsException&) {
                return tars::TARSCLIENTDECODEERR;
            }
            onPush(value);
            return tars::TARSSERVERSUCCESS;
        }
    };

`, iface.Name)
	for _, promise := range []bool{false, true} {
		class := base
		if promise {
			class += "Promise"
		}
		fmt.Fprintf(b, "    class %s : public tars::ServantProxyCallback {\n    public:\n        virtual ~%s() {}\n", class, class)
		for _, op := range iface.Operations {
			g.callbackMethods(b, op, ns, promise, handle)
			if promise {
				fmt.Fprintf(b, `        %[1]s(const tars::Promise<Promise%[2]sPtr> &p) : _promise_%[2]s(p) {}
        virtual void callback_%[2]s(const Promise%[2]sPtr &ptr) { _promise_%[2]s.setValue(ptr); }
        virtual void callback_%[2]s_exception(tars::Int32 code) {
            _promise_%[2]s.setException(tars::copyException("%[2]s failed", code));
        }
    protected:
        tars::Promise<Promise%[2]sPtr> _promise_%[2]s;
    public:
`, class, op.Name)
			}
		}
		if !promise {
			b.WriteString(`        const std::map<std::string, std::string> &getResponseContext() const override {
            auto *data = tars::CallbackThreadData::getData();
            if (!data->getContextValid()) throw tars::TC_Exception("no response context");
            return data->getResponseContext();
        }
    protected:
        virtual void _beginResponse(const std::map<std::string, std::string> &context) {
            tars::CallbackThreadData::getData()->setResponseContext(context);
        }
        virtual void _endResponse() { tars::CallbackThreadData::getData()->delResponseContext(); }
    private:
`)
			fmt.Fprintf(b, `        struct ResponseScope {
            %[1]s &owner;
            ResponseScope(%[1]s &cb, const std::map<std::string, std::string> &context)
                : owner(cb) { owner._beginResponse(context); }
            ~ResponseScope() { owner._endResponse(); }
        };
    public:
`, class)
		}
		b.WriteString(`        int onDispatch(tars::ReqMessagePtr _msg) override {
            const auto &_rsp = *_msg->response;
            auto _it = _rsp.status.find("TARS_FUNC");
            const auto &_func = _it == _rsp.status.end() ? _msg->request.sFuncName : _it->second;
`)
		for _, op := range iface.Operations {
			g.callbackCase(b, op, ns, promise)
		}
		b.WriteString("            return tars::TARSSERVERNOFUNCERR;\n        }\n    };\n")
		fmt.Fprintf(b, "    typedef %s<%s> %sPtr;\n\n", handle, class, class)
	}
	fmt.Fprintf(b, `    class %[1]sCoroPrxCallback : public %[1]sPrxCallback {
    public:
        const std::map<std::string, std::string> &getResponseContext() const override { return _mRspContext; }
        virtual void setResponseContext(const std::map<std::string, std::string> &context) { _mRspContext = context; }
    protected:
        void _beginResponse(const std::map<std::string, std::string> &context) override { setResponseContext(context); }
        void _endResponse() override {}
        std::map<std::string, std::string> _mRspContext;
    };
    typedef %[1]sPrxCallbackHandle<%[1]sCoroPrxCallback> %[1]sCoroPrxCallbackPtr;

`, iface.Name)
}

// Use the same field order and enum encoding for deferred replies and onDispatch.
func (g *Generator) responseValues(b *strings.Builder, op *ast.Operation, ns, indent, encoding string) {
	for _, f := range responseFields(op) {
		if encoding == "binary" {
			g.emitCppWriteParam(b, indent, f.name, f.typ, f.tag, ns)
			continue
		}
		key, value := f.name, f.name
		if _, ok := g.isEnum(f.typ, ns); ok {
			value = "(tars::Int32)" + value
		}
		if f.tag == 0 {
			key = "tars_ret"
			if encoding == "tup" {
				fmt.Fprintf(b, "%s_tarsAttr_.put(\"\", %s);\n", indent, value)
			}
		}
		if encoding == "tup" {
			fmt.Fprintf(b, "%s_tarsAttr_.put(%q, %s);\n", indent, key, value)
		} else {
			fmt.Fprintf(b, "%s_obj->value[%q] = tars::JsonOutput::writeJson(%s);\n", indent, key, value)
		}
	}
}

func (g *Generator) asyncResponses(b *strings.Builder, op *ast.Operation, ns string) {
	var params string
	for _, f := range responseFields(op) {
		params += ", " + g.formatCppParamDecl(&ast.ParamDecl{Name: f.name, Type: f.typ}, ns)
	}
	fmt.Fprintf(b, `        static void async_response_%s(tars::TarsCurrentPtr _current%s) {
            if (_current->getRequestVersion() == tars::TUPVERSION) {
                UniAttribute<tars::BufferWriterVector, tars::BufferReader> _tarsAttr_;
                _tarsAttr_.setVersion(_current->getRequestVersion());
`, op.Name, params)
	g.responseValues(b, op, ns, "                ", "tup")
	if !g.noTrace && !g.noJSON {
		b.WriteString("                std::vector<char> _traceBuffer;\n                _tarsAttr_.encode(_traceBuffer);\n")
		g.trace(b, op, ns, "SS", "_traceBuffer.size()", "deferred", "")
		b.WriteString("                _current->sendResponse(tars::TARSSERVERSUCCESS, _traceBuffer);\n")
	} else {
		g.trace(b, op, ns, "SS", "0", "deferred", "")
		b.WriteString("                _current->sendResponse(tars::TARSSERVERSUCCESS, _tarsAttr_);\n")
	}
	if !g.noJSON {
		b.WriteString(`            } else if (_current->getRequestVersion() == tars::JSONVERSION) {
                tars::JsonValueObjPtr _obj = new tars::JsonValueObj();
`)
		g.responseValues(b, op, ns, "                ", "json")
		b.WriteString(`                std::vector<char> _buf;
                tars::TC_Json::writeValue(_obj, _buf);
`)
		g.trace(b, op, ns, "SS", "_buf.size()", "deferred", "")
		b.WriteString(`                _current->sendResponse(tars::TARSSERVERSUCCESS, _buf);
`)
	}
	b.WriteString(`            } else {
                tars::TarsOutputStream<tars::BufferWriterVector> _os;
`)
	g.responseValues(b, op, ns, "                ", "binary")
	g.trace(b, op, ns, "SS", "_os.getLength()", "deferred", "")
	b.WriteString(`                _current->sendResponse(tars::TARSSERVERSUCCESS, _os);
            }
        }
`)
	fmt.Fprintf(b, `        static void async_response_push_%s(tars::CurrentPtr _current%s,
            const std::map<std::string, std::string> &_context = tars::Current::TARS_STATUS()) {
            tars::TarsOutputStream<tars::BufferWriterVector> _os;
`, op.Name, params)
	g.responseValues(b, op, ns, "            ", "binary")
	fmt.Fprintf(b, "            _current->sendPushResponse(tars::TARSSERVERSUCCESS, %q, _os, _context);\n        }\n", op.Name)
}
