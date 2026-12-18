// Package distribution implements tarsc's built-in, dependency-free package commands.
package distribution

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
)

type Asset struct {
	File      string `json:"file"`
	SHA       string `json:"sha256"`
	BinarySHA string `json:"binary_sha256"`
}
type Lock struct {
	Version   string           `json:"version"`
	Commit    string           `json:"commit"`
	BuiltAt   string           `json:"built_at"`
	Platforms map[string]Asset `json:"platforms"`
}

var Platforms = []string{"darwin-arm64", "darwin-amd64", "linux-amd64", "linux-arm64", "linux-armv7", "windows-amd64", "windows-arm64"}
var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.-]+)?$`)
var shaPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func Host() string {
	if runtime.GOOS == "linux" && runtime.GOARCH == "arm" {
		return "linux-armv7"
	}
	return runtime.GOOS + "-" + runtime.GOARCH
}

func Exe(host string) string {
	if strings.HasPrefix(host, "windows-") {
		return "tarsc.exe"
	}
	return "tarsc"
}

func (l Lock) asset(host string) (Asset, error) {
	a, ok := l.Platforms[host]
	if !ok {
		return a, i18n.Errorf("unsupported host: %s", "不支持的宿主机: %s", host)
	}
	known := false
	for _, p := range Platforms {
		known = known || p == host
	}
	if !known || !versionPattern.MatchString(l.Version) || a.File != "tarsc-v"+l.Version+"-"+host+".zip" || !shaPattern.MatchString(a.SHA) || !shaPattern.MatchString(a.BinarySHA) {
		return a, i18n.Errorf("invalid asset in lock: %s", "锁文件中的安装包无效: %s", host)
	}
	return a, nil
}

func Command(action string, args []string, version string) error {
	return CommandIn(i18n.Detect(), action, args, version)
}

func CommandIn(lang i18n.Language, action string, args []string, version string) error {
	switch action {
	case "install", "uninstall", "resolve", "bundle":
	default:
		return manageIn(lang, action, args, version)
	}
	requested := fsVersion(args)
	if action == "install" && requested {
		return manageIn(lang, action, args, version)
	}
	fs := commandFlags(action, lang)
	lock := fs.String("lock", "", lang.Text("trusted tarsc.lock (resolve and bundle default to ./tarsc.lock)", "可信的 tarsc.lock 文件（resolve 和 bundle 默认使用 ./tarsc.lock）"))
	assets := fs.String("assets", "", lang.Text("offline ZIP directory", "离线 ZIP 目录"))
	prefix := fs.String("prefix", "", lang.Text("installation or staging prefix (default ~/.local)", "安装或暂存目录前缀（默认 ~/.local）"))
	var aliases []string
	if action == "install" {
		fs.Func("alias", lang.Text("legacy command name, repeatable", "旧版命令名，可重复指定"), func(name string) error {
			if !validAlias(name) {
				return i18n.Errorf("unsupported alias %q", "不支持的别名 %q", name)
			}
			aliases = append(aliases, name)
			return nil
		})
	}
	if err := parseFlags(fs, args, lang); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return i18n.Errorf("unexpected argument %q", "多余的参数 %q", fs.Arg(0))
	}
	if *prefix == "" && (action == "install" || action == "uninstall") && len(aliases) == 0 && *lock == "" && *assets == "" {
		return manageIn(lang, action, nil, version)
	}
	if *prefix == "" {
		home, err := os.UserHomeDir()
		if err != nil && action != "resolve" {
			return err
		}
		*prefix = filepath.Join(home, ".local")
	}
	dir, err := filepath.Abs(*prefix)
	if err != nil {
		return err
	}
	var src, expected string
	if *lock == "" && *assets == "" && (action == "install" || action == "uninstall") {
		// Standalone downloads can install themselves without a package tree.
		src, err = os.Executable()
		if err != nil {
			return err
		}
		expected, err = fileSHA(src)
		if err != nil {
			return err
		}
	} else {
		if *lock == "" {
			*lock = "tarsc.lock"
		}
		raw, err := os.ReadFile(*lock)
		if err != nil {
			return err
		}
		var l Lock
		if err = json.Unmarshal(raw, &l); err != nil {
			return err
		}
		if action == "bundle" {
			path, err := Bundle(dir, *assets, l, raw)
			if err == nil {
				fmt.Println(path)
			}
			return err
		}
		a, err := l.asset(Host())
		if err != nil {
			return err
		}
		expected = a.BinarySHA
		if action != "uninstall" {
			src, err = resolve(l.Version, a, *assets)
			if err != nil {
				return err
			}
		}
	}
	if action == "resolve" {
		fmt.Println(src)
		return nil
	}
	bin := filepath.Join(dir, "bin")
	if action == "uninstall" {
		return uninstall(bin, expected)
	}
	if err := install(bin, src, expected, aliases); err != nil {
		return err
	}
	fmt.Println(filepath.Join(bin, Exe(Host())))
	return nil
}

func commandFlags(action string, lang i18n.Language) *flag.FlagSet {
	fs := flag.NewFlagSet("tarsc "+action, flag.ContinueOnError)
	if lang == i18n.Chinese {
		// Suppress flag's automatic English error before the localized usage.
		fs.SetOutput(io.Discard)
	}
	fs.Usage = func() {
		if lang == i18n.Chinese {
			fs.SetOutput(os.Stderr)
			defer fs.SetOutput(io.Discard)
		}
		suffix := ""
		if action == "use" {
			suffix = " VERSION[@SHA256]"
		}
		fmt.Fprintf(fs.Output(), "%s tarsc %s%s [--lang=en|zh]\n", lang.Text("Usage:", "用法:"), action, suffix)
		fs.PrintDefaults()
	}
	return fs
}

// FlagSet keeps the unconsumed arguments on failure. Use the original argument
// for context without translating text produced by Go's flag package.
func parseFlags(fs *flag.FlagSet, args []string, lang i18n.Language) error {
	err := fs.Parse(args)
	if err == nil || errors.Is(err, flag.ErrHelp) || lang != i18n.Chinese {
		return err
	}
	if i := len(args) - fs.NArg() - 1; i >= 0 {
		arg := args[i]
		key, _, inline := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if strings.HasPrefix(arg, "-") && fs.Lookup(key) == nil {
			return fmt.Errorf("未知选项: %s", arg)
		}
		if !inline && fs.Lookup(key) != nil && i == len(args)-1 {
			return fmt.Errorf("选项 %s 缺少参数值", arg)
		}
		return fmt.Errorf("无效的参数: %q", arg)
	}
	return errors.New("命令参数无效")
}
