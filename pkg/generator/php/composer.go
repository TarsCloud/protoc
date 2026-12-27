package php

import (
	"fmt"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

var identifier = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_]*$")

type binding struct {
	ns, dir, servant string
	server           bool
	standalone       bool
}

func composer(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) error {
	if req.File == nil {
		return i18n.Errorf("Composer generation requires linked IDL files", "生成 Composer 配置需要已链接的 IDL 文件")
	}
	if v := req.Option("withServant", "false"); v != "true" && v != "false" {
		return i18n.Errorf("invalid withServant value %q", "无效的 withServant 值 %q", v)
	}
	parts := []string{req.Options["appName"], req.Options["serverName"], req.Options["objName"]}
	prefix := req.Options["namespacePrefix"]
	ns := strings.Join(parts, "\\")
	if prefix != "" {
		ns = prefix + "\\" + ns
	}
	for _, id := range append(parts, strings.Split(ns, "\\")...) {
		if !identifier.MatchString(id) {
			return i18n.Errorf("invalid PHP namespace component %q", "无效的 PHP 命名空间组成部分 %q", id)
		}
	}
	b := binding{ns: ns, dir: strings.Join(parts, "/"), servant: strings.Join(parts, "."), server: req.BoolOption("withServant", false)}
	files := append(append([]*compiler.FileDescriptor{}, req.File.TransitiveDeps...), req.File)
	for _, file := range files {
		src, err := os.ReadFile(file.DiskPath)
		if err != nil {
			return err
		}
		if err = ctx.WriteFile(path.Join(b.dir, "tars", path.Base(file.Name)), src); err != nil {
			return err
		}
		for _, n := range file.Document.Namespaces {
			linked := *req
			linked.File = file
			n, err := linked.ResolvedNamespace(n)
			if err != nil {
				return err
			}
			for _, s := range n.Structs {
				if err := ctx.WriteFile(path.Join(b.dir, "classes", s.Name+".php"), b.structure(s)); err != nil {
					return err
				}
			}
			for _, e := range n.Enums {
				var out strings.Builder
				fmt.Fprintf(&out, "<?php\nnamespace %s\\classes;\nfinal class %s {\n", ns, e.Name)
				for _, m := range e.Members {
					fmt.Fprintf(&out, "    const %s = %d;\n", m.Name, m.Value)
				}
				out.WriteString("}\n")
				if err := ctx.WriteFile(path.Join(b.dir, "classes", e.Name+".php"), []byte(out.String())); err != nil {
					return err
				}
			}
			if file == req.File {
				for _, i := range n.Interfaces {
					if err := ctx.WriteFile(path.Join(b.dir, i.Name+"Servant.php"), b.service(i)); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

type phpType struct{ kind, method, expr string }

func (t phpType) annotation() string { return strings.ReplaceAll(t.expr, "new ", "") }
func (t phpType) complex() bool      { return strings.HasPrefix(t.expr, "new ") }
func (b binding) describe(t ast.Type) phpType {
	switch v := t.(type) {
	case *ast.VectorType:
		return phpType{"vector", "Vector", "new \\TARS_Vector(" + b.describe(v.ElementType).expr + ")"}
	case *ast.MapType:
		return phpType{"map", "Map", "new \\TARS_Map(" + b.describe(v.KeyType).expr + "," + b.describe(v.ValueType).expr + ")"}
	case *ast.CustomType:
		if v.ResolvedKind == ast.ResolvedEnum {
			return phpType{"int", "Int32", "\\TARS::INT32"}
		}
		if b.standalone {
			ns := v.Namespace
			if ns == "" {
				ns = b.ns
			}
			return phpType{"struct", "Struct", "new \\" + ns + "\\" + v.TypeName_ + "()"}
		}
		return phpType{"struct", "Struct", "new \\" + b.ns + "\\classes\\" + v.TypeName_ + "()"}
	case *ast.BuiltinType:
		if v.Kind != ast.KindVoid {
			method := []string{"", "Bool", "Char", "Short", "Int32", "Int64", "Float", "Double", "String"}[v.Kind]
			if v.IsUnsigned {
				method = fmt.Sprintf("UInt%d", v.UnsignedBits())
				return phpType{fmt.Sprintf("unsigned %s", map[int]string{8: "byte", 16: "short", 32: "int"}[v.UnsignedBits()]), method, "\\TARS::" + strings.ToUpper(method)}
			}
			return phpType{v.TypeName(), method, "\\TARS::" + strings.ToUpper(method)}
		}
	}
	return phpType{kind: "void"}
}
func (b binding) structure(s *ast.Struct) []byte {
	var code, fields, init strings.Builder
	schema := make(map[int]string)
	if !b.standalone {
		fmt.Fprintf(&code, "<?php\nnamespace %s\\classes;\nclass %s extends \\TARS_Struct {\n", b.ns, s.Name)
	} else {
		fmt.Fprintf(&code, "class %s extends \\TARS_Struct {\n", s.Name)
	}
	for _, x := range s.Fields {
		t := b.describe(x.Type)
		def := ""
		if x.HasDefault {
			def = " = " + b.fieldDefault(x)
		}
		// The extension uses this schema value on both write and read. Keep
		// older bindings (without metadata) on their existing behavior.
		metadata := ""
		if !x.IsRequired && !t.complex() {
			value := strings.TrimPrefix(def, " = ")
			if value == "" {
				switch t.method {
				case "String":
					value = "''"
				case "Bool":
					value = "false"
				default:
					value = "0"
				}
			}
			if t.method == "Float" || t.method == "Double" {
				// Casts are invalid in PHP property constant expressions.
				value = "(" + value + " * 1.0)"
			}
			def = " = " + value
			metadata = ",'default'=>" + value
		}
		fmt.Fprintf(&code, "    const %s = %d;\n    public $%s%s;\n", strings.ToUpper(x.Name), x.Tag, x.Name, def)
		schema[x.Tag] = fmt.Sprintf("        %d => array('name'=>'%s','required'=>%t,'type'=>\\TARS::%s%s),\n", x.Tag, x.Name, x.IsRequired, strings.ToUpper(t.method), metadata)
		if t.complex() {
			fmt.Fprintf(&init, "        $this->%s = %s;\n", x.Name, t.expr)
		}
	}
	for _, x := range s.WireFields() {
		fields.WriteString(schema[x.Tag])
	}
	fmt.Fprintf(&code, "    protected static $_fields = array(\n%s    );\n    public function __construct() {\n        parent::__construct('%s_%s', self::$_fields);\n%s    }\n}\n", fields.String(), strings.ReplaceAll(b.servant, ".", "_"), s.Name, init.String())
	return []byte(code.String())
}

const clientImports = `use Tars\client\Communicator;
use Tars\client\CommunicatorConfig;
use Tars\client\RequestPacket;
use Tars\client\TUPAPIWrapper;

`

func (b binding) service(i *ast.Interface) []byte {
	var code strings.Builder
	f := func(s string, args ...any) { fmt.Fprintf(&code, s, args...) }
	if !b.standalone {
		f("<?php\nnamespace %s;\n", b.ns)
	}
	if b.server {
		f("interface %sServant {\n", i.Name)
	} else {
		if !b.standalone {
			code.WriteString(clientImports)
		}
		name := i.Name + "Servant"
		if b.standalone {
			name = i.Name + "Proxy implements " + i.Name + "Servant"
		}
		f(`class %s {
    protected $_communicator, $_iVersion, $_iTimeout;
    public $_servantName = '%s';
    public $_contexts = array(), $_statuses = array();

    public function __construct(CommunicatorConfig $config) {
        // Older phptars builds silently decode compact negative integers as unsigned bytes.
        static $checked = false;
        if (!$checked && extension_loaded('phptars')) {
            $probe = -99;
            $wire = \TUPAPI::putInt32(1, $probe, 1);
            if (\TUPAPI::getInt32(1, $wire, true, 1) !== -99) {
                throw new \RuntimeException('Unsafe phptars integer decoding. Upgrade phptars or rebuild with -fsigned-char.');
            }
            $checked = true;
        }
`, name, b.servant)
		if b.standalone {
			f("        $this->_servantName = $config->getServantName();\n")
		} else {
			f("        $config->setServantName($this->_servantName);\n")
		}
		f(`        $this->_communicator = new Communicator($config);
        $this->_iVersion = $config->getIVersion();
        $this->_iTimeout = $config->getAsyncInvokeTimeout() ?: 2;
    }

    public function tarsSetPushCallback($callback) {
        $this->_communicator->setPushCallback($callback);
    }

    public function tarsSetTypedPushCallback($class, callable $callback) {
        $this->tarsSetPushCallback(function ($data) use ($class, $callback) {
            $message = new $class();
            // The extension accepts a tagged struct. Push carries the bare fields.
            TUPAPIWrapper::getStruct('push', 0, $message, "\x0a".$data."\x0b", 1);
            $callback($message);
        });
    }

    public function tarsPollPush($timeoutMs = 1000) {
        return $this->_communicator->pollPush($timeoutMs);
    }
`)
	}
	for _, op := range i.Operations {
		var params []string
		f("    /**\n")
		for _, out := range []bool{false, true} {
			for _, p := range op.Params {
				if p.IsOut != out {
					continue
				}
				t := b.describe(p.Type)
				hint, note, ref := "", "", ""
				if t.complex() {
					note = " " + strings.ReplaceAll(t.annotation(), "()", "")
				}
				if t.kind == "struct" {
					hint = strings.TrimSpace(note) + " "
				}
				if out {
					ref = "&"
					note += " =out="
				}
				f("     * @param %s $%s%s\n", t.kind, p.Name, note)
				params = append(params, hint+ref+"$"+p.Name)
			}
		}
		ret := b.describe(op.ReturnType)
		f("     * @return %s", ret.kind)
		if ret.complex() {
			f(" %s", strings.ReplaceAll(ret.annotation(), "()", ""))
		}
		f("\n     */\n    public function %s(%s)", op.Name, strings.Join(params, ", "))
		if b.server {
			f(";\n")
			continue
		}
		f(` {
        $__packet = new RequestPacket();
        $__packet->_iVersion = $this->_iVersion;
        $__packet->_funcName = __FUNCTION__;
        $__packet->_servantName = $this->_servantName;
        $__packet->_contexts = $this->_contexts;
        $__packet->_statuses = $this->_statuses;
`)
		for idx, p := range op.Params {
			if p.IsOut {
				continue
			}
			t := b.describe(p.Type)
			arg := "$" + p.Name
			if t.kind == "vector" || t.kind == "map" {
				item := "$__value"
				if t.kind == "map" {
					item = "array($__key => $__value)"
				}
				f("        $__items = %s;\n        foreach (%s as $__key => $__value) { $__items->pushBack(%s); }\n", t.expr, arg, item)
				arg = "$__items"
			}
			f("        $__packet->_encodeBufs['%s'] = TUPAPIWrapper::put%s('%s', %d, %s, $this->_iVersion);\n", p.Name, t.method, p.Name, idx+1, arg)
		}
		f("        $__buf = $this->_communicator->invoke($__packet, $this->_iTimeout);\n")
		decode := func(t phpType, name string, tag int) {
			dst := "$" + name
			if tag == 0 {
				dst = "$__result"
			}
			extra, assign := "", dst+" = "
			if t.kind == "struct" {
				if tag == 0 {
					f("        %s = %s;\n", dst, t.expr)
				}
				extra = dst + ", "
				assign = ""
			} else if t.complex() {
				extra = t.expr + ", "
			}
			if t.method == "String" {
				// Old tars-client compares strings to zero. Only recover a
				// present, valid string, never a missing field or decode error.
				f(`        try {
            %s = TUPAPIWrapper::getString('%s', %d, $__buf, $this->_iVersion);
        } catch (\Exception $__error) {
            $__text = \TUPAPI::getString($this->_iVersion === 1 ? %d : '%s', $__buf, true, $this->_iVersion);
            if (!is_string($__text) || ($__text !== '' && !(is_numeric($__text) && $__text < 0))) {
                throw $__error;
            }
            %s = $__text;
        }
`, dst, name, tag, tag, name, dst)
				return
			}
			f("        %sTUPAPIWrapper::get%s('%s', %d, %s$__buf, $this->_iVersion);\n", assign, t.method, name, tag, extra)
		}
		for idx, p := range op.Params {
			if p.IsOut {
				decode(b.describe(p.Type), p.Name, idx+1)
			}
		}
		if ret.kind != "void" {
			decode(ret, "", 0)
			f("        return $__result;\n")
		}
		f("    }\n")
	}
	f("}\n")
	return []byte(code.String())
}

func (b binding) fieldDefault(x *ast.Field) string {
	t := b.describe(x.Type)

	if x.HasDefault {
		val := x.DefaultValue
		if t.kind == "string" {
			if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
				val = val[1 : len(val)-1]
			}
			val = "'" + strings.NewReplacer("\\", "\\\\", "'", "\\'").Replace(val) + "'"
		}
		if v, ok := x.Type.(*ast.CustomType); ok && v.ResolvedKind == ast.ResolvedEnum && val != "" && !strings.ContainsAny(val[:1], "-0123456789") {
			tokens := strings.Split(val, "::")
			val = v.TypeName_ + "::" + tokens[len(tokens)-1]
			if b.standalone && v.Namespace != "" {
				val = "\\" + v.Namespace + "\\" + val
			}
		}
		return val
	}
	return ""
}
