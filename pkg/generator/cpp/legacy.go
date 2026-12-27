package cpp

import (
	"fmt"
	"strings"

	"github.com/TarsCloud/protoc/pkg/ast"
)

// Older proxies insert TARS_MASTER_KEY themselves. Current SDKs have removed
// the setter. Use insert on a copy to preserve an explicit caller value.
const masterContext = `    private:
        template<class P>
        static auto _masterContext(P* proxy, const TARS_CONTEXT& ctx, int)
            -> decltype(proxy->tars_setMasterFlag(true), ctx) {
            proxy->tars_setMasterFlag(true);
            return ctx;
        }
        template<class P>
        static TARS_CONTEXT _masterContext(P* proxy, TARS_CONTEXT ctx, long) {
            ctx.insert(std::make_pair("TARS_MASTER_KEY", proxy->tars_moduleName()));
            return ctx;
        }
    public:
`

func (g *Generator) requestContext() string {
	if g.master {
		return "_masterContext(this, context, 0)"
	}
	return "context"
}

func (g *Generator) sqlMethods(b *strings.Builder, s *ast.Struct, ns string) {
	b.WriteString(`        tars::TC_Mysql::RECORD_DATA& toSql(tars::TC_Mysql::RECORD_DATA& _mycols) const {
`)
	var read strings.Builder
	for _, f := range s.Fields {
		name := "this->" + f.Name
		col := fmt.Sprintf("_mysrd[%q]", f.Name)
		db := "DB_INT"
		write := "tars::TC_Common::tostr(" + name + ")"
		typ := g.toCppTypeWithNs(f.Type, ns)
		decode := name + " = tars::TC_Common::strto<" + typ + ">(" + col + ")"
		if v, ok := f.Type.(*ast.BuiltinType); ok {
			switch v.Kind {
			case ast.KindFloat, ast.KindDouble:
				db = "DB_STR"
			case ast.KindString:
				db = "DB_STR"
				write = "tars::TC_Common::trim(" + name + ")"
				decode = name + " = tars::TC_Common::trim(" + col + ")"
			}
		} else if _, ok := g.isEnum(f.Type, ns); ok {
			decode = name + " = static_cast<" + typ + ">(tars::TC_Common::strto<tars::Int32>(" + col + "))"
		} else {
			db = "DB_STR"
			write = "tars::TC_Json::writeValue(tars::JsonOutput::writeJson(" + name + "))"
			decode = "tars::JsonInput::readJson(" + name + ", tars::TC_Json::getValue(" + col + "), false)"
		}
		fmt.Fprintf(b, "            _mycols[%q] = std::make_pair(tars::TC_Mysql::%s, %s);\n", f.Name, db, write)
		fmt.Fprintf(&read, "            %s;\n", decode)
	}
	b.WriteString(`            return _mycols;
        }
        void fromSql(tars::TC_Mysql::MysqlRecord& _mysrd) {
            resetDefautlt();
`)
	b.WriteString(read.String())
	b.WriteString("        }\n")
}

func (g *Generator) xmlMethods(b *strings.Builder, s *ast.Struct, ns string) {
	b.WriteString(`    private:
        bool _cdata_format;
    public:
        void setXmlFormat(bool cdata = false) { _cdata_format = cdata; }
        tars::XmlValueObjPtr writeToXml() const {
            tars::XmlValueObjPtr _obj = new tars::XmlValueObj();
`)
	for _, f := range s.Fields {
		name := "this->" + f.Name
		value, condition := name, ""
		optional := !g.writeDefaults && !f.IsRequired
		switch f.Type.(type) {
		case *ast.BuiltinType:
			if optional {
				condition = "if (" + name + " != " + g.getCppDefault(f) + ") "
			} else {
				value += ", _cdata_format"
			}
		case *ast.VectorType, *ast.MapType:
			if optional {
				condition = "if (!" + name + ".empty()) "
			}
		default:
			if _, ok := g.isEnum(f.Type, ns); ok {
				value = "(tars::Int32)" + name + ", _cdata_format"
			}
		}
		fmt.Fprintf(b, "            %s_obj->value[%q] = tars::XmlOutput::writeXml(%s);\n", condition, f.Name, value)
	}
	b.WriteString(`            return _obj;
        }
        string writeToXmlString() const { return tars::TC_Xml::writeValue(writeToXml()); }
        void readFromXml(const tars::XmlValuePtr& _p, bool isRequire = true) {
            resetDefautlt();
            auto _obj = tars::XmlValueObjPtr::dynamicCast(_p);
            if (!_obj) {
                if (isRequire) throw tars::TC_Xml_Exception("expected XML object");
                return;
            }
`)
	for _, f := range s.Fields {
		g.xmlRead(b, ns, "this->", f.Name, f.Type, f.IsRequired)
	}
	b.WriteString(`        }
        void readFromXmlString(const string& str) { readFromXml(tars::TC_Xml::getValue(str)); }
`)
}

func (g *Generator) xmlRead(b *strings.Builder, ns, prefix, name string, t ast.Type, required bool) {
	dest := prefix + name
	if _, ok := g.isEnum(t, ns); ok {
		fmt.Fprintf(b, "            { tars::Int32 _v = (tars::Int32)%s; tars::XmlInput::readXml(_v, _obj->value[%q], %t); %s = (%s)_v; }\n", dest, name, required, dest, g.toCppTypeWithNs(t, ns))
	} else {
		fmt.Fprintf(b, "            tars::XmlInput::readXml(%s, _obj->value[%q], %t);\n", dest, name, required)
	}
}

// TC_Common::matchPeriod matches exact names or a nonempty suffix via *.
// Bare --xml generates struct helpers only.
func (g *Generator) xmlOperation(name string) bool {
	for _, pattern := range g.xmlOps {
		prefix, wild := strings.CutSuffix(strings.TrimSpace(pattern), "*")
		if (!wild && name == prefix) || (wild && len(name) > len(prefix) && strings.HasPrefix(name, prefix)) {
			return true
		}
	}
	return false
}

func (g *Generator) xmlRequest(b *strings.Builder, op *ast.Operation, ns string) {
	b.WriteString(`                else if (_current->getRequestVersion() == tars::XMLVERSION) {
                    auto _obj = tars::XmlValueObjPtr::dynamicCast(tars::TC_Xml::getValue(_current->getRequestBuffer()));
                    if (!_obj) throw tars::TC_Xml_Exception("expected XML request");
`)
	for _, p := range op.Params {
		g.xmlRead(b, ns, "", p.Name, p.Type, !p.IsOut)
	}
	b.WriteString("                }\n")
}

func (g *Generator) xmlResponse(b *strings.Builder, op *ast.Operation, ns string) {
	b.WriteString(`                    else if (_current->getRequestVersion() == tars::XMLVERSION) {
                        tars::XmlValueObjPtr _obj = new tars::XmlValueObj();
`)
	for _, f := range responseFields(op) {
		key, value := f.name, f.name
		if f.tag == 0 {
			v, ok := f.typ.(*ast.BuiltinType)
			if !ok || v.Kind > ast.KindLong {
				continue
			}
			key = "ret"
		}
		if _, ok := g.isEnum(f.typ, ns); ok {
			value = "(tars::Int32)" + value
		}
		fmt.Fprintf(b, "                        _obj->value[%q] = tars::XmlOutput::writeXml(%s);\n", key, value)
	}
	b.WriteString("                        tars::TC_Xml::writeValue(_obj, _sResponseBuffer);\n                    }\n")
}
