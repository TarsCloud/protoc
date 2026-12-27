package compiler

import (
	"slices"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
)

// Only built-in backends have a closed option set. Android and Kotlin already
// validate each option themselves. External plugins receive the raw parameter.
var builtinOptions = map[string]string{
	"c":          "header check-default:bool enum_prefix:bool",
	"cpp":        "header check-default:bool os:bool unjson:bool without-trace:bool currentPriority:bool sql:bool xml:bool xml-ops tarsMaster:bool",
	"csharp":     "compat:tars2cs base-package runtime:tup|wup",
	"objc":       "compat:tars2oc models_only:bool arc:bool nonamespace:bool with-namespace header",
	"swift":      "models_only:bool namespaced:bool codec_only:bool",
	"java":       "package_prefix package mode:all|servant|client servant:bool check-default:bool",
	"rust":       "enum_default:zero|first",
	"go":         "compat:tars2go module import_prefix imports tarsPath E:bool add-servant:bool module-cycle:bool module-upper:bool without-trace:bool json-omitempty:bool dispatch-reporter:bool debug:bool",
	"python":     "runtime:kernel|legacy layout:flat|module import_prefix base-package",
	"php":        "compat:composer|tup|wup|protocol withServant:bool appName serverName objName namespacePrefix",
	"node":       "compat:tars2node ts:bool dts:bool " + nodeOptions,
	"typescript": nodeOptions,
}

const nodeOptions = "runtime:tars web:bool server:bool client:bool stream-path rpc-path long_type:number|string|bigint bool_default:bool string-binary-encoding:bool enum-reverse-mappings:bool r:bool r-minimal:bool r-reserved optimize:0|s base relative:bool"

func validateBuiltinOptions(lang string, opts map[string]string) error {
	schema, known := builtinOptions[lang]
	if !known || len(opts) == 0 {
		return nil
	}
	rules := map[string]string{}
	for _, rule := range strings.Fields(schema) {
		key, values, _ := strings.Cut(rule, ":")
		rules[key] = values
	}
	for key, val := range opts {
		rule, ok := rules[key]
		if !ok {
			return i18n.Errorf("unknown %s option %q", "未知的 %s 选项 %q", lang, key)
		}
		if rule == "bool" {
			switch strings.ToLower(val) {
			case "true", "1", "yes", "on", "t":
				opts[key] = "true"
				continue
			case "false", "0", "no", "off", "f":
				opts[key] = "false"
				continue
			}
		}
		if val == "" || rule == "bool" || (rule != "" && !slices.Contains(strings.Split(rule, "|"), val)) {
			return i18n.Errorf("invalid %s option %s=%q", "无效的 %s 选项 %s=%q", lang, key, val)
		}
	}
	incompatible := func(key string) error {
		return i18n.Errorf("%s option %q is not supported in this mode", "%s 当前模式不支持选项 %q", lang, key)
	}
	for key := range opts {
		switch lang {
		case "go":
			if opts["compat"] == "" && key != "module" && key != "import_prefix" {
				return incompatible(key)
			}
			if key == "import_prefix" && (opts["compat"] != "" || opts["module"] != "") {
				return incompatible(key)
			}
		case "cpp":
			if key == "xml-ops" && opts["xml"] != "true" {
				return incompatible(key)
			}
		case "php":
			if opts["compat"] == "" || (opts["compat"] != "composer" && key != "compat") {
				return incompatible(key)
			}
		case "objc":
			if (opts["compat"] == "" && key != "models_only") || (opts["compat"] != "" && key == "models_only") {
				return incompatible(key)
			}
		case "csharp":
			if opts["compat"] == "" {
				return incompatible(key)
			}
		case "java":
			if key == "servant" && opts["mode"] != "" || key == "package" && opts["package_prefix"] != "" {
				return incompatible(key)
			}
		case "node", "typescript":
			if key == "base" && opts["relative"] != "true" {
				return incompatible(key)
			}
			if key != "web" && opts["runtime"] == "" && opts["compat"] == "" && opts["web"] != "true" {
				return incompatible(key)
			}
			if opts["web"] == "true" && (key == "string-binary-encoding" && opts[key] == "true" || key == "bool_default" || key == "rpc-path" || key == "stream-path") {
				return incompatible(key)
			}
		}
	}
	return nil
}
