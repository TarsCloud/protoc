package php

import (
	"fmt"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

// Legacy tars.php wraps values in objects, including scalars and container prototypes.
func tupType(t ast.Type) string {
	switch v := t.(type) {
	case *ast.BuiltinType:
		if v.IsUnsigned && v.Kind == ast.KindByte {
			return "c_short"
		}
		return [...]string{"", "c_char", "c_char", "c_short", "c_int", "c_int64", "c_float", "c_double", "c_string"}[v.Kind]
	case *ast.CustomType:
		if v.ResolvedKind == ast.ResolvedEnum {
			return "c_int"
		}
		return v.TypeName_
	case *ast.VectorType:
		return "c_vector(new " + tupType(v.ElementType) + ")"
	case *ast.MapType:
		return "c_map(new " + tupType(v.KeyType) + ",new " + tupType(v.ValueType) + ")"
	}
	panic("invalid TUP field type")
}

func generateTup(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) error {
	if err := req.ValidateFlatNames(); err != nil {
		return err
	}
	// Existing tars.php consumers include this filename verbatim.
	path := req.BaseName + "_wup.php"
	marker, err := req.SourceMarker(path, "<?php //")
	if err != nil {
		return err
	}
	if marker == "" {
		marker = "<?php\n"
	}
	var out strings.Builder
	out.WriteString(marker + "require_once('tars.php');\n")
	seen := map[string]bool{}
	for _, ns := range req.Document.Namespaces {
		for _, s := range ns.Structs {
			id := strings.ToLower(s.Name)
			if seen[id] {
				return i18n.Errorf("duplicate TUP class %q", "重复的 TUP 类 %q", s.Name)
			}
			seen[id] = true
			fmt.Fprintf(&out, "\nclass %s extends c_struct\n{\n", s.Name)
			fields := s.WireFields()
			for _, f := range fields {
				fmt.Fprintf(&out, "    public $%s;\n", f.Name)
			}
			out.WriteString("    public function __clone()\n    {\n")
			for _, f := range fields {
				fmt.Fprintf(&out, "        $this->%s = clone $this->%s;\n", f.Name, f.Name)
			}
			out.WriteString("    }\n    public function __construct()\n    {\n")
			for _, f := range fields {
				fmt.Fprintf(&out, "        $this->%s = new %s;\n", f.Name, tupType(f.Type))
			}
			fmt.Fprintf(&out, "    }\n    public function get_class_name()\n    {\n        return \"%s.%s\";\n    }\n", ns.Name, s.Name)
			out.WriteString("    public function write(&$_out,$tag)\n    {\n        tars_header::_pack_header($_out,'c_struct_begin',$tag);\n")
			for _, f := range fields {
				fmt.Fprintf(&out, "        $this->%s->write($_out,%d);\n", f.Name, f.Tag)
			}
			out.WriteString("        tars_header::_pack_header($_out,'c_struct_end',0);\n    }\n")
			out.WriteString("    public function read(&$_in,$tag,$isRequire = true)\n    {\n        tars_header::_check_struct($_in,$type,$tag,$isRequire);\n        tars_header::_unpack_header($_in,$type,$this_tag);\n")
			for _, f := range fields {
				fmt.Fprintf(&out, "        $this->%s->read($_in,%d,%t);\n", f.Name, f.Tag, f.IsRequired)
			}
			out.WriteString("        $this->_skip_struct($_in);\n    }\n}\n")
		}
	}
	return ctx.WriteFile(path, []byte(out.String()))
}
