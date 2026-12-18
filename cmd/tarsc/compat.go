package main

import (
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
)

// These are argument adapters, not a claim of runtime API compatibility.
// Only translate options whose semantics are known for the selected tool.
var legacyTools = map[string]string{
	"tars2c": "c", "tars2cpp": "cpp", "tars2go": "go", "tars2py": "python", "tars2python": "python",
	"tars2android": "android", "tars2node": "node", "tars2java": "java", "tars2php": "php", "tars2cs": "csharp", "tars2oc": "objc",
}

func compatArgs(name string, args []string) ([]string, error) {
	if len(args) > 0 && strings.HasPrefix(args[0], "--compat=") {
		requested := strings.TrimPrefix(args[0], "--compat=")
		if legacyTools[requested] == "" || (legacyTools[name] != "" && name != requested) {
			return nil, i18n.Errorf("invalid or conflicting compatibility mode %q", "兼容模式无效或冲突: %q", requested)
		}
		name, args = requested, args[1:]
	}
	lang := legacyTools[name]
	if lang == "" {
		return args, nil
	}
	var flags, inputs []string
	out := "."
	var module string
	var imports []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			inputs = append(inputs, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") {
			inputs = append(inputs, arg)
			continue
		}
		key, value, eq := strings.Cut(arg, "=")
		if lang == "go" {
			if strings.HasPrefix(key, "--") {
				key = key[1:]
			}
			switch key {
			case "-E", "-add-servant", "-module-cycle", "-module-upper", "-without-trace", "-json-omitempty", "-dispatch-reporter", "-debug":
				enabled := true
				if eq {
					v, e := strconv.ParseBool(value)
					if e != nil {
						return nil, e
					}
					enabled = v
				}
				flags = append(flags, "--go_opt="+key[1:]+"="+strconv.FormatBool(enabled))
				continue
			case "-manifest_out", "-dependency_out":
				key = "-" + key
			}
		}
		switch {
		case arg == "--version" || arg == "--list-langs" || arg == "--help" || arg == "-h" || arg == "--no-color":
			flags = append(flags, arg)
			continue
		case arg == "--with-tars" && (lang == "csharp" || lang == "objc" || lang == "c" || lang == "android" || lang == "cpp" || lang == "node" || lang == "python"):
			// The unified parser already permits reserved Tars names.
			continue
		case lang == "csharp" && arg == "--with-servant":
			// The original C# tool accepts this flag but only emits codecs.
			continue
		case lang == "objc" && (arg == "--arc" || arg == "--nonamespace"):
			flags = append(flags, "--objc_opt="+arg[2:]+"=true")
			continue
		case lang == "objc" && key == "--with-namespace", lang == "csharp" && key == "--base-package":
		case lang == "android" && key == "--with-charset" && (!eq || strings.EqualFold(value, "UTF8") || strings.EqualFold(value, "UTF-8")):
			// Charset is configured on the runtime streams, not in the generated model.
			continue
		case lang == "android" && (arg == "--not-force-array" || arg == "--with-JavaBeanRule" || arg == "--client"):
			flags = append(flags, "--android_opt="+arg[2:]+"=true")
			continue
		case lang == "android" && (key == "--base-package" || key == "--extends-package" || key == "--check-default"):
		case lang == "php" && arg == "--composer":
			flags = append(flags, "--php_opt=compat=composer")
			continue
		case lang == "php" && (key == "--appName" || key == "--serverName" || key == "--objName" || key == "--namespacePrefix" || key == "--withServant"):
			if !eq || value == "" || strings.Contains(value, ",") {
				return nil, i18n.Errorf("invalid PHP option %q", "无效的 PHP 选项 %q", arg)
			}
			flags = append(flags, "--php_opt="+arg[2:])
			continue
		case lang == "node" && (arg == "--client" || arg == "--server" || arg == "--ts" || arg == "--dts"):
			flags = append(flags, "--node_opt="+arg[2:]+"=true")
			continue
		case key == "--manifest_out" || key == "--dependency_out":
		case lang == "python" && (key == "--base-package" || key == "---base-package" || key == "--import-preffix"):
		case lang == "cpp" && (arg == "--os" || arg == "--unjson"):
			flags = append(flags, "--cpp_opt="+arg[2:]+"=true")
			continue
		case lang == "cpp" && arg == "--without-trace":
			// No call-chain tracing is emitted by this backend.
			continue
		case lang == "node" && arg == "--allow-reserved-namespace":
			// Reserved IDL namespaces are allowed by the parser.
			continue
		case lang == "node" && (key == "--rpc-path" || key == "--stream-path"):
		case (lang == "c" || lang == "cpp") && (key == "--header" || key == "--check-default"):
		case lang == "go" && (key == "-outdir" || key == "-module" || key == "-include" || key == "-I" || key == "-tarsPath"):
		case lang != "go" && (key == "--dir" || key == "--include"):
		default:
			return nil, i18n.Errorf("%s: unsupported legacy option %q", "%s: 不支持的旧版选项 %q", name, arg)
		}
		if !eq {
			i++
			if i >= len(args) || strings.HasPrefix(args[i], "-") {
				return nil, i18n.Errorf("%s: missing value for %s", "%s: 选项 %s 缺少参数值", name, key)
			}
			value = args[i]
		}
		if value == "" {
			return nil, i18n.Errorf("%s: empty value for %s", "%s: 选项 %s 的值为空", name, key)
		}
		if (lang == "objc" && key == "--with-namespace") || (lang == "csharp" && key == "--base-package") || (lang == "android" && (key == "--base-package" || key == "--extends-package" || key == "--check-default")) {
			if strings.Contains(value, ",") {
				return nil, i18n.Errorf("invalid %s option %q", "无效的 %s 选项 %q", lang, arg)
			}
			flags = append(flags, "--"+lang+"_opt="+key[2:]+"="+value)
			continue
		}
		switch key {
		case "-outdir", "--dir":
			out = value
		case "-I":
			imports = append(imports, value)
		case "-tarsPath":
			flags = append(flags, "--go_opt=tarsPath="+value)
		case "-include":
			flags = append(flags, "-I", strings.Join(strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' || (r == ':' && filepath.Separator == '/') }), ";"))
		case "--include":
			flags = append(flags, "-I", value)
		case "--base-package", "---base-package":
			// The legacy generator uses relative imports and ignores this option.
		case "--import-preffix":
			flags = append(flags, "--python_opt=import_prefix="+value)
		case "--rpc-path", "--stream-path":
			if strings.Contains(value, ",") {
				return nil, i18n.Errorf("%s: comma in module path", "%s: 模块路径中不能有逗号", name)
			}
			flags = append(flags, "--node_opt="+key[2:]+"="+value)
		case "--check-default":
			if value != "true" && value != "false" {
				return nil, i18n.Errorf("invalid --check-default value %q", "无效的 --check-default 值 %q", value)
			}
			flags = append(flags, "--"+lang+"_opt=check-default="+value)
		case "--header":
			if strings.Contains(value, ",") {
				return nil, i18n.Errorf("%s: comma in --header", "%s: --header 中不能有逗号", name)
			}
			flags = append(flags, "--"+lang+"_opt=header="+value)
		case "-module":
			module = value
		default:
			flags = append(flags, key+"="+value)
		}
	}
	if lang == "csharp" || lang == "objc" {
		flags = append(flags, "--"+lang+"_opt=compat="+name)
	}
	if lang == "node" {
		flags = append(flags, "--node_opt=compat=tars2node")
	}
	if lang == "python" {
		flags = append(flags, "--python_opt=layout=flat")
	}
	if lang == "go" {
		flags = append(flags, "--go_opt=compat=tars2go")
		if len(imports) > 0 {
			flags = append(flags, "--go_opt=imports="+strings.Join(imports, ";"))
		}
	}
	if module != "" {
		// The classic generator appends Outdir to the module before importing peers.
		flags = append(flags, "--go_opt=module="+path.Join(module, filepath.ToSlash(out)))
	}
	flags = append(flags, "--"+lang+"_out="+out, "--")
	return append(flags, inputs...), nil
}
