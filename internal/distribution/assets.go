package distribution

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/TarsCloud/protoc/internal/i18n"
)

//go:embed sdk/resolve.cmake sdk/resolve.cjs
var helpers embed.FS

func Sum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func fileSHA(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func matches(path, expected string) bool {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || (Exe(Host()) == "tarsc" && fi.Mode().Perm()&0111 == 0) {
		return false
	}
	sum, err := fileSHA(path)
	return err == nil && sum == expected
}

func unpack(data []byte, a Asset, host string) ([]byte, error) {
	if Sum(data) != a.SHA {
		return nil, i18n.Errorf("archive SHA256 mismatch", "压缩包 SHA256 不匹配")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	if len(z.File) != 1 || z.File[0].Name != Exe(host) || !z.File[0].Mode().IsRegular() {
		return nil, i18n.Errorf("expected exactly one host executable", "压缩包中应只有一个宿主机可执行文件")
	}
	r, err := z.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	body, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if Sum(body) != a.BinarySHA {
		return nil, i18n.Errorf("executable SHA256 mismatch", "可执行文件 SHA256 不匹配")
	}
	return body, nil
}

const cnbRoot = "https://maven.cnb.cool/tarsyun/tarsc/-/packages/tars/tarsc/"

func latestStable(data []byte) (string, error) {
	var metadata struct {
		Versions []string `xml:"versioning>versions>version"`
	}
	if err := xml.Unmarshal(data, &metadata); err != nil {
		return "", err
	}
	// Backfilling an older version can change Maven's release pointer.
	var best string
	for _, v := range metadata.Versions {
		if versionPattern.MatchString(v) && !strings.Contains(v, "-") && newer(v, best) {
			best = v
		}
	}
	if best == "" {
		return "", i18n.Errorf("no stable tarsc version in CNB Maven metadata", "CNB Maven 元数据中没有稳定版 tarsc")
	}
	return best, nil
}

func assetURL(version, name string) string {
	if mirror := os.Getenv("TARSC_MIRROR"); mirror != "" {
		tag := "v" + version
		if version == "" {
			tag = "latest"
		}
		return strings.TrimRight(mirror, "/") + "/" + tag + "/" + name
	}
	prefix := cnbRoot + version + "/tarsc-" + version
	switch name {
	case "tarsc.lock":
		return prefix + ".lock"
	case "tarsc.lock.sig":
		return prefix + "-signature.sig"
	default:
		return prefix + strings.TrimPrefix(name, "tarsc-v"+version)
	}
}

func download(version, name string) ([]byte, error) {
	return fetch(assetURL(version, name))
}

func fetch(address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if u.Scheme == "file" && u.Host == "" {
		path := u.Path
		if len(path) > 2 && path[0] == '/' && path[2] == ':' {
			path = path[1:]
		}
		return os.ReadFile(filepath.FromSlash(path))
	}
	client := http.Client{Timeout: 45 * time.Second}
	resp, err := client.Get(u.String())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, i18n.Errorf("download %s: %s", "下载 %s: %s", u.Redacted(), resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 128<<20))
}

func resolve(version string, a Asset, local string) (string, error) {
	path, legacy := os.Getenv("TARSC_EXECUTABLE"), os.Getenv("TARSC_BIN")
	if path == "" {
		path = legacy
	}
	if path != "" {
		if legacy != "" && !same(path, legacy) {
			return "", i18n.Errorf("conflicting compiler paths", "编译器路径冲突")
		}
		if !matches(path, a.BinarySHA) {
			return "", i18n.Errorf("invalid or mismatched compiler: %s", "编译器无效或版本不匹配: %s", path)
		}
		return filepath.Abs(path)
	}
	if p, err := exec.LookPath(Exe(Host())); err == nil && matches(p, a.BinarySHA) {
		return filepath.Abs(p)
	}
	return cache(version, a, local, "")
}

func cache(version string, a Asset, local, source string) (string, error) {
	root, err := cacheRoot()
	if err != nil {
		return "", err
	}
	dir, err := filepath.Abs(filepath.Join(root, version, Host(), a.BinarySHA))
	if err != nil {
		return "", err
	}
	dest := filepath.Join(dir, Exe(Host()))
	if matches(dest, a.BinarySHA) {
		return dest, nil
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	lock, err := exclusive(filepath.Join(dir, ".lock"))
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if matches(dest, a.BinarySHA) {
		return dest, nil
	}
	var body []byte
	if source != "" {
		body, err = os.ReadFile(source)
		if err != nil {
			return "", err
		}
		if Sum(body) != a.BinarySHA {
			return "", i18n.Errorf("source SHA256 mismatch", "源文件 SHA256 不匹配")
		}
	} else {
		var data []byte
		switch {
		case local != "":
			data, err = os.ReadFile(filepath.Join(local, a.File))
		case os.Getenv("TARSC_OFFLINE") == "1":
			return "", i18n.Errorf("offline: need %s %s at %s or use --assets with %s", "离线模式需要 %s %s，路径为 %s，或通过 --assets 提供 %s", version, Host(), dest, a.File)
		default:
			data, err = download(version, a.File)
		}
		if err != nil {
			return "", err
		}
		body, err = unpack(data, a, Host())
		if err != nil {
			return "", err
		}
	}
	tmp, err := os.MkdirTemp(dir, ".stage-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	stage := filepath.Join(tmp, Exe(Host()))
	if err = os.WriteFile(stage, body, 0755); err != nil {
		return "", err
	}
	if err = os.Rename(stage, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// Bundle assembles an offline SDK without executing any target binaries.
func Bundle(prefix, assets string, l Lock, raw []byte) (string, error) {
	if assets == "" || len(l.Platforms) == 0 {
		return "", i18n.Errorf("bundle requires --assets and a nonempty lock", "bundle 需要 --assets 和非空锁文件")
	}
	dest := filepath.Join(prefix, "tarsc-sdk")
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return "", i18n.Errorf("use a fresh staging directory: %s", "请使用新的暂存目录: %s", dest)
	}
	if err := os.MkdirAll(prefix, 0755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(prefix, ".bundle-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	stage := filepath.Join(tmp, "tarsc-sdk")
	for host := range l.Platforms {
		a, err := l.asset(host)
		if err != nil {
			return "", err
		}
		data, err := os.ReadFile(filepath.Join(assets, a.File))
		if err != nil {
			return "", err
		}
		body, err := unpack(data, a, host)
		if err != nil {
			return "", err
		}
		dir := filepath.Join(stage, host)
		if err = os.MkdirAll(dir, 0755); err != nil {
			return "", err
		}
		if err = os.WriteFile(filepath.Join(dir, Exe(host)), body, 0755); err != nil {
			return "", err
		}
		if err = os.WriteFile(filepath.Join(dir, "binary.sha256"), []byte(a.BinarySHA+"\n"), 0644); err != nil {
			return "", err
		}
	}
	for _, name := range []string{"resolve.cmake", "resolve.cjs"} {
		data, err := helpers.ReadFile("sdk/" + name)
		if err != nil {
			return "", err
		}
		if err = os.WriteFile(filepath.Join(stage, name), data, 0644); err != nil {
			return "", err
		}
	}
	if err = os.WriteFile(filepath.Join(stage, "tarsc.lock"), raw, 0644); err != nil {
		return "", err
	}
	return dest, os.Rename(stage, dest)
}
