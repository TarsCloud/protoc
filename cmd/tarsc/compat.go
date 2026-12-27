package main

import (
	"os"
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
	var module, base, runtime string
	legacySDK := false
	relative := false
	phpTUP, composer, protocol := false, false, false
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
		case lang == "objc" && key == "--header":
		case (lang == "csharp" || lang == "python" || lang == "php") && key == "--runtime":
		case arg == "--legacy-sdk" && (lang == "android" || lang == "csharp" || lang == "python" || lang == "php"):
			legacySDK = true
			continue
		case lang == "android" && arg == "--agent":
			flags = append(flags, "--android_opt=agent=true")
			continue
		case lang == "objc" && key == "--with-namespace", lang == "csharp" && key == "--base-package":
		case lang == "android" && key == "--with-charset":
			// The old tool accepts a bare flag, and sets the charset only on
			// the generator. The runtime streams determine the wire encoding.
			if !eq && i+1 < len(args) && androidCharset(args[i+1]) {
				i++
			}
			if eq && !androidCharset(value) {
				return nil, i18n.Errorf("unsupported Android charset %q", "不支持的 Android 字符集 %q", value)
			}
			continue
		case lang == "android" && (arg == "--not-force-array" || arg == "--with-JavaBeanRule" || arg == "--client"):
			flags = append(flags, "--android_opt="+arg[2:]+"=true")
			continue
		case lang == "android" && (key == "--base-package" || key == "--extends-package" || key == "--check-default"):
		case lang == "php" && (arg == "--tup" || arg == "--wup" || arg == "--with-tars"):
			phpTUP = true
			continue
		case lang == "php" && (key == "--coder" || key == "--header" || key == "--check-default"):
			// The C++ tars2php accepts these switches but always emits the same TUP structs.
			phpTUP = true
		case lang == "php" && arg == "--composer":
			composer = true
			flags = append(flags, "--php_opt=compat=composer")
			continue
		case lang == "php" && (key == "--appName" || key == "--serverName" || key == "--objName" || key == "--namespacePrefix" || key == "--withServant"):
			if !eq || value == "" || strings.Contains(value, ",") {
				return nil, i18n.Errorf("invalid PHP option %q", "无效的 PHP 选项 %q", arg)
			}
			flags = append(flags, "--php_opt="+arg[2:])
			continue
		case lang == "cpp" && key == "--xml":
			flags = append(flags, "--cpp_opt=xml=true")
			if eq && value != "" && value != "[]" {
				list := strings.TrimSuffix(strings.TrimPrefix(value, "["), "]")
				flags = append(flags, "--cpp_opt=xml-ops="+strings.ReplaceAll(list, ",", ";"))
			}
			continue
		case lang == "node" && (key == "--r-reserved" || key == "--optimize"):
		case lang == "node" && (arg == "--r-minimal" || arg == "--relative" || arg == "--r" || arg == "--string-binary-encoding" || arg == "--enum-reverse-mappings"):
			if arg == "--relative" {
				relative = true
			}
			flags = append(flags, "--node_opt="+arg[2:]+"=true")
			continue
		case lang == "node" && (key == "--base" || key == "--long-type" || key == "--bool-default"):
		case lang == "node" && (arg == "--client" || arg == "--server" || arg == "--ts" || arg == "--dts" || arg == "--web"):
			flags = append(flags, "--node_opt="+arg[2:]+"=true")
			continue
		case key == "--manifest_out" || key == "--dependency_out":
		case lang == "python" && (key == "--base-package" || key == "---base-package" || key == "--import-preffix"):
		case lang == "cpp" && (arg == "--sql" || arg == "--tarsMaster" || arg == "--os" || arg == "--unjson" || arg == "--without-trace" || arg == "--currentPriority"):
			flags = append(flags, "--cpp_opt="+arg[2:]+"=true")
			continue
		case lang == "node" && arg == "--allow-reserved-namespace":
			// Reserved IDL namespaces are allowed by the parser.
			continue
		case lang == "node" && (key == "--rpc-path" || key == "--stream-path"):
		case lang == "java" && (key == "--check-default" || key == "--checkDefault"):
			key = "--check-default"
		case lang == "java" && (key == "--package-prefix" || key == "--packagePrefixName" || key == "--servant"):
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
		if lang == "php" && (key == "--coder" || key == "--header" || key == "--check-default") {
			if key == "--check-default" && value != "true" && value != "false" {
				return nil, i18n.Errorf("invalid --check-default value %q", "无效的 --check-default 值 %q", value)
			}
			continue
		}
		switch key {
		case "--r-reserved":
			flags = append(flags, "--node_opt=r-reserved="+strings.ReplaceAll(value, ",", ";"))
		case "--optimize":
			if strings.Contains(value, ",") {
				return nil, i18n.Errorf("invalid --optimize", "无效的 --optimize")
			}
			flags = append(flags, "--node_opt=optimize="+strings.ToLower(value))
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
			if lang == "python" {
				if strings.Contains(value, ",") {
					return nil, i18n.Errorf("invalid Python package", "Python 包名无效")
				}
				flags = append(flags, "--python_opt=base-package="+value)
			}
		case "--base":
			base = value
		case "--long-type", "--bool-default", "--runtime":
			if key == "--runtime" {
				runtime = strings.ToLower(value)
			}
			if lang == "php" {
				switch value {
				case "protocol":
					protocol = true
				case "tup", "wup":
					phpTUP = true
				default:
					return nil, i18n.Errorf("unknown PHP runtime %q", "未知 PHP 运行库 %q", value)
				}
				continue
			}
			if strings.Contains(value, ",") {
				return nil, i18n.Errorf("invalid value for %s", "%s 的值无效", key)
			}
			flags = append(flags, "--"+lang+"_opt="+strings.ReplaceAll(key[2:], "-", "_")+"="+strings.ToLower(value))
		case "--import-preffix":
			flags = append(flags, "--python_opt=import_prefix="+value)
		case "--rpc-path", "--stream-path":
			if strings.Contains(value, ",") {
				return nil, i18n.Errorf("%s: comma in module path", "%s: 模块路径中不能有逗号", name)
			}
			flags = append(flags, "--node_opt="+key[2:]+"="+value)
		case "--package-prefix", "--packagePrefixName":
			if strings.Contains(value, ",") {
				return nil, i18n.Errorf("invalid Java package prefix", "Java 包前缀无效")
			}
			flags = append(flags, "--java_opt=package_prefix="+value)
		case "--servant":
			switch value {
			case "true":
				flags = append(flags, "--java_opt=mode=servant")
			case "false":
				flags = append(flags, "--java_opt=mode=client")
			default:
				return nil, i18n.Errorf("invalid --servant value %q", "无效的 --servant 值 %q", value)
			}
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
	if base != "" {
		abs, err := filepath.Abs(base)
		if err != nil {
			return nil, err
		}
		if info, err := os.Stat(abs); err != nil || !info.IsDir() {
			return nil, i18n.Errorf("invalid base directory %q", "基础目录无效 %q", base)
		}
		rooted := func(v string) string {
			if filepath.IsAbs(v) {
				return v
			}
			return filepath.Join(abs, v)
		}
		for i, v := range inputs {
			inputs[i] = rooted(v)
		}
		out = rooted(out)
		for i, v := range flags {
			if v == "-I" {
				dirs := strings.Split(flags[i+1], ";")
				for j, dir := range dirs {
					dirs[j] = rooted(dir)
				}
				flags[i+1] = strings.Join(dirs, ";")
			}
		}
		flags = append(flags, "-I", abs)
		if relative && strings.Contains(abs, ",") {
			return nil, i18n.Errorf("comma in base path", "基础路径中不能有逗号")
		}
		if relative {
			flags = append(flags, "--node_opt=base="+abs)
		}
	}
	// Keep the existing defaults for migrated applications. This opt-in
	// selects the original tool's layout and runtime together.
	if legacySDK {
		switch lang {
		case "android":
			flags = append(flags, "--android_opt=agent=true")
		case "php":
			phpTUP = true
		case "csharp", "python":
			want := "legacy"
			if lang == "csharp" {
				want = "wup"
			}
			if runtime != "" && runtime != want {
				return nil, i18n.Errorf("--legacy-sdk conflicts with --runtime=%s", "--legacy-sdk 与 --runtime=%s 冲突", runtime)
			}
			if runtime == "" {
				flags = append(flags, "--"+lang+"_opt=runtime="+want)
			}
		}
	}
	if protocol {
		if phpTUP || composer {
			return nil, i18n.Errorf("conflicting PHP runtimes", "PHP 运行库冲突")
		}
		flags = append(flags, "--php_opt=compat=protocol")
	}
	if phpTUP {
		if composer {
			return nil, i18n.Errorf("legacy TUP flags conflict with --composer", "旧 TUP 参数与 --composer 冲突")
		}
		flags = append(flags, "--php_opt=compat=tup")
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

func androidCharset(value string) bool {
	switch strings.ToUpper(value) {
	case "GBK", "UTF-8", "UTF8":
		return true
	}
	return false
}
