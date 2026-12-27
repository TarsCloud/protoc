package php

import (
	"fmt"
	"strings"

	"github.com/TarsCloud/protoc/pkg/ast"
)

// The historical native PHP backend used Tars\Protocol, independently of
// both the C++ TUP generator and the Composer phptars extension.
func (b binding) protocolModel(out *strings.Builder, s *ast.Struct) {
	fmt.Fprintf(out, "class %s extends \\Tars\\Protocol\\TarsStruct {\n", s.Name)
	var schema, init, encode, decode strings.Builder
	for _, f := range s.WireFields() {
		kind, initial := "int", "0"
		switch v := f.Type.(type) {
		case *ast.BuiltinType:
			switch v.Kind {
			case ast.KindString:
				kind, initial = "string", "''"
			case ast.KindBool:
				kind, initial = "bool", "false"
			case ast.KindFloat, ast.KindDouble:
				kind, initial = "float", "0.0"
			}
		case *ast.VectorType:
			kind, initial = "vector", "[]"
		case *ast.MapType:
			kind, initial = "map", "[]"
		case *ast.CustomType:
			kind = v.TypeName_
			if v.ResolvedKind != ast.ResolvedEnum {
				initial = "null"
				fmt.Fprintf(&init, "        $this->%s = %s;\n", f.Name, b.describe(v).expr)
			}
		}
		if f.HasDefault {
			initial = b.fieldDefault(f)
		}
		fmt.Fprintf(out, "    public $%s = %s;\n", f.Name, initial)
		fmt.Fprintf(&schema, "        %d => ['%s', '%s', %t],\n", f.Tag, f.Name, kind, f.IsRequired)
		fmt.Fprintf(&encode, "        $os->write($this->%s, %d);\n", f.Name, f.Tag)
		fmt.Fprintf(&decode, "        $this->%s = $is->read(%d, %t, $this->%s);\n", f.Name, f.Tag, f.IsRequired, f.Name)
	}
	fmt.Fprintf(out, `    protected static $_fields = [
%s    ];
    public function __construct() {
        parent::__construct();
%s    }
    public function encode(\Tars\Protocol\TarsOutputStream $os) {
%s    }
    public function decode(\Tars\Protocol\TarsInputStream $is) {
%s    }
}
`, schema.String(), init.String(), encode.String(), decode.String())
}

// Keep the inherited constructor. The historical proxy supplied no transport.
// An application can provide one without changing any operation signatures.
func protocolService(out *strings.Builder, iface *ast.Interface) {
	var methods strings.Builder
	fmt.Fprintf(out, "interface %sServant {\n", iface.Name)
	for _, op := range iface.Operations {
		var args []string
		for _, p := range op.Params {
			arg := "$" + p.Name
			if p.IsOut {
				arg = "&" + arg
			}
			args = append(args, arg)
		}
		params := strings.Join(args, ", ")
		fmt.Fprintf(out, "    public function %s(%s);\n", op.Name, params)
		fmt.Fprintf(&methods, `    public function %s(%s) {
        if (!$this->_tarsInvoker) throw new \LogicException('Configure tarsSetInvoker before calling the proxy');
        return call_user_func($this->_tarsInvoker, '%s', [%s]);
    }
`, op.Name, params, op.Name, params)
	}
	fmt.Fprintf(out, `}
class %sProxy extends \Tars\Client\CommunicatorConfig implements %sServant {
    private $_tarsInvoker;
    public function tarsSetInvoker(callable $invoker) { $this->_tarsInvoker = $invoker; }
%s}
`, iface.Name, iface.Name, methods.String())
}
