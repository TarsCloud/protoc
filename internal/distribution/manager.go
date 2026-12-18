package distribution

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/TarsCloud/protoc/internal/i18n"
)

func userRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".tars"), nil
}

func cacheRoot() (string, error) {
	if root := os.Getenv("TARSC_CACHE_DIR"); root != "" {
		return filepath.Abs(root)
	}
	dir, err := userRoot()
	return filepath.Join(dir, "versions"), err
}

func fsVersion(args []string) bool {
	for _, arg := range args {
		if arg == "--version" || strings.HasPrefix(arg, "--version=") {
			return true
		}
	}
	return false
}

// share is deliberately local only. The SDK adapter verifies the executable
// before invoking it. Recheck both the source and any cached copy here.
func share(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var l Lock
	if err = json.Unmarshal(raw, &l); err != nil {
		return err
	}
	a, err := l.asset(Host())
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if !matches(self, a.BinarySHA) {
		// A project can opt into a previously downloaded version without
		// replacing its bundled bootstrap or allowing network access.
		dest, err := (selection{l.Version, a.BinarySHA}).path()
		if err != nil {
			return i18n.Errorf("SDK SHA256 mismatch and no locked copy: %w", "SDK 的 SHA256 不匹配，且没有锁定的副本: %w", err)
		}
		fmt.Println(dest)
		return nil
	}
	dest, err := cache(l.Version, a, "", self)
	if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EROFS) {
		dest = self
		err = nil
	}
	if err == nil {
		fmt.Println(dest)
	}
	return err
}

type selection struct {
	Version string
	Digest  string
}

func (s selection) path() (string, error) {
	if !versionPattern.MatchString(s.Version) || !shaPattern.MatchString(s.Digest) {
		return "", i18n.Errorf("invalid compiler selection", "编译器选择无效")
	}
	root, err := cacheRoot()
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, s.Version, Host(), s.Digest, Exe(Host()))
	if !matches(path, s.Digest) {
		return "", i18n.Errorf("missing or corrupt compiler: %s", "编译器不存在或已损坏: %s", path)
	}
	return path, nil
}

func installed() ([]selection, error) {
	root, err := cacheRoot()
	if err != nil {
		return nil, err
	}
	dirs, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []selection
	for _, d := range dirs {
		if !d.IsDir() || !versionPattern.MatchString(d.Name()) {
			continue
		}
		hashes, err := os.ReadDir(filepath.Join(root, d.Name(), Host()))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, h := range hashes {
			s := selection{d.Name(), h.Name()}
			if h.IsDir() && shaPattern.MatchString(h.Name()) {
				if _, err := s.path(); err == nil {
					entries = append(entries, s)
				}
			}
		}
	}
	return entries, nil
}

type profile struct{ Current, Previous selection }

func active(root string) (profile, error) {
	var state profile
	bin := filepath.Join(root, "bin")
	target, err := os.Readlink(bin)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil || filepath.Dir(target) != filepath.Join(root, "profiles") {
		return state, i18n.Errorf("refusing to replace unmanaged %s", "拒绝替换未受管理的 %s", bin)
	}
	raw, err := os.ReadFile(filepath.Join(target, ".profile"))
	if err != nil {
		return state, err
	}
	err = json.Unmarshal(raw, &state)
	return state, err
}

// A single directory link switches every alias together. Keep old profiles
// available for processes that have already resolved the previous link.
func activate(root string, state profile, next selection) error {
	src, err := next.path()
	if err != nil {
		return err
	}
	if state.Current == next {
		return nil
	}
	profiles := filepath.Join(root, "profiles")
	if err = os.MkdirAll(profiles, 0755); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(profiles, "bin-")
	if err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			os.RemoveAll(dir)
		}
	}()
	paths, err := targets(dir, []string{"tars2cpp", "tars2go", "tars2py", "tars2python", "tars2node", "tars2android", "tars2c", "tars2cs", "tars2oc", "tars2case", "tarsmerge"})
	if err != nil {
		return err
	}
	for _, path := range paths {
		if err = os.Link(src, path); err != nil {
			// Cache directories may live on a separate volume.
			if path == paths[0] {
				data, readErr := os.ReadFile(src)
				if readErr != nil {
					return readErr
				}
				if Sum(data) != next.Digest {
					return i18n.Errorf("compiler changed during installation", "安装期间编译器已更改")
				}
				err = os.WriteFile(path, data, 0755)
			} else {
				err = os.Link(paths[0], path)
			}
			if err != nil {
				return err
			}
		}
	}
	raw, err := json.Marshal(profile{next, state.Current})
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, ".profile"), raw, 0644); err != nil {
		return err
	}
	if err = switchProfile(root, dir); err != nil {
		return err
	}
	published = true
	return nil
}

func manage(action string, args []string, version string) error {
	return manageIn(i18n.Detect(), action, args, version)
}

func manageIn(lang i18n.Language, action string, args []string, version string) error {
	fs := commandFlags(action, lang)
	var requested, lock string
	switch action {
	case "share", "update-lock":
		fs.StringVar(&lock, "lock", "tarsc.lock", lang.Text("project lock path", "项目锁文件路径"))
	case "install":
		fs.StringVar(&requested, "version", "", lang.Text("signed release to install", "待安装的签名版本"))
	}
	if err := parseFlags(fs, args, lang); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if action == "use" {
		if fs.NArg() != 1 {
			return i18n.Errorf("usage: tarsc use VERSION[@SHA256]", "用法: tarsc use VERSION[@SHA256]")
		}
	} else if fs.NArg() != 0 {
		return i18n.Errorf("unexpected argument %q", "多余的参数 %q", fs.Arg(0))
	}
	if action == "share" {
		return share(lock)
	}
	root, err := userRoot()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(root, 0755); err != nil {
		return err
	}
	guard, err := exclusive(filepath.Join(root, ".manager.lock"))
	if err != nil {
		return err
	}
	defer guard.Close()
	state, err := active(root)
	if err != nil {
		return err
	}
	var next selection
	switch action {
	case "uninstall":
		if state.Current.Version == "" {
			return i18n.Errorf("no managed installation", "没有受管理的安装")
		}
		return os.Remove(filepath.Join(root, "bin"))
	case "list", "use":
		entries, err := installed()
		if err != nil {
			return err
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Version < entries[j].Version })
		for _, s := range entries {
			key := s.Version + "@" + s.Digest
			if action == "list" {
				marker := " "
				if s == state.Current {
					marker = "*"
				}
				fmt.Println(marker, key)
			} else if fs.Arg(0) == s.Version || fs.Arg(0) == key {
				if next.Version != "" {
					return i18n.Errorf("multiple builds: use VERSION@SHA256", "存在多个构建，请使用 VERSION@SHA256")
				}
				next = s
			}
		}
		if action == "list" {
			return nil
		}
		if next.Version == "" {
			return i18n.Errorf("version not installed for this host", "当前宿主机未安装此版本")
		}
	case "rollback":
		next = state.Previous
		if next.Version == "" {
			return i18n.Errorf("no previous version", "没有可回退的版本")
		}
	case "install", "upgrade", "check-update", "update-lock":
		if action == "install" && requested == "" {
			self, err := os.Executable()
			if err != nil {
				return err
			}
			digest, err := fileSHA(self)
			if err != nil {
				return err
			}
			if !versionPattern.MatchString(version) {
				return i18n.Errorf("invalid version", "版本无效")
			}
			if _, err = cache(version, Asset{BinarySHA: digest}, "", self); err != nil {
				return err
			}
			next = selection{version, digest}
		} else {
			next, err = update(action, requested, lock, state.Current, version)
			if err != nil || action == "check-update" || action == "update-lock" {
				return err
			}
		}
	default:
		return i18n.Errorf("unknown management action", "未知的管理命令")
	}
	if err = activate(root, state, next); err == nil {
		fmt.Println(filepath.Join(root, "bin", Exe(Host())))
	}
	return err
}
