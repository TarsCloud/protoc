// Command package creates a release from the supported host binaries.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/TarsCloud/protoc/compat"
	"github.com/TarsCloud/protoc/internal/distribution"
)

func archive(exe string, data []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := zip.FileHeader{Name: exe, Method: zip.Deflate}
	h.SetMode(0755)
	w, err := zw.CreateHeader(&h)
	if err != nil {
		return nil, err
	}
	if _, err = w.Write(data); err != nil {
		return nil, err
	}
	if err = zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func sourceArchive(tree fs.FS, dir string) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	err := fs.WalkDir(tree, dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(tree, path)
		if err != nil {
			return err
		}
		h := tar.Header{Name: path, Mode: 0644, Size: int64(len(data))}
		if d.Name() == "tarsc" || d.Name() == "tarsc.exe" {
			h.Mode = 0755
		}
		if err = tw.WriteHeader(&h); err != nil {
			return err
		}
		_, err = tw.Write(data)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err = tw.Close(); err != nil {
		return nil, err
	}
	if err = gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func packageCompat(root string) error {
	data, err := sourceArchive(compat.Sources, "cpp")
	if err != nil {
		return err
	}
	const name = "tarsc-compat.tar.gz"
	if err := os.WriteFile(filepath.Join(root, name), data, 0644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "tarsc-compat.sha256"), []byte(distribution.Sum(data)+"  "+name+"\n"), 0644)
}

func release(root, version, commit, date string) error {
	l := distribution.Lock{Version: version, Commit: commit, BuiltAt: date, Platforms: map[string]distribution.Asset{}}
	var sums strings.Builder
	for _, host := range distribution.Platforms {
		exe := distribution.Exe(host)
		data, err := os.ReadFile(filepath.Join(root, host, exe))
		if err != nil {
			return err
		}
		payload, err := archive(exe, data)
		if err != nil {
			return err
		}
		name := fmt.Sprintf("tarsc-v%s-%s.zip", version, host)
		if err = os.WriteFile(filepath.Join(root, name), payload, 0644); err != nil {
			return err
		}
		asset := distribution.Asset{File: name, SHA: distribution.Sum(payload), BinarySHA: distribution.Sum(data)}
		l.Platforms[host] = asset
		fmt.Fprintf(&sums, "%s  %s\n", asset.SHA, name)
		if host == distribution.Host() {
			if err = os.WriteFile(filepath.Join(root, exe), data, 0755); err != nil {
				return err
			}
		}
	}
	raw, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp, err := os.MkdirTemp(root, ".sdk-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if _, err = distribution.Bundle(tmp, root, l, raw); err != nil {
		return err
	}
	sdk, err := sourceArchive(os.DirFS(tmp), "tarsc-sdk")
	if err != nil {
		return err
	}
	for name, data := range map[string][]byte{
		"tarsc.lock": raw, "checksums.txt": []byte(sums.String()), "tarsc-sdk.tar.gz": sdk,
		"tarsc-sdk.sha256": []byte(distribution.Sum(sdk) + "  tarsc-sdk.tar.gz\n"),
	} {
		if err = os.WriteFile(filepath.Join(root, name), data, 0644); err != nil {
			return err
		}
	}
	return packageCompat(root)
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--compat-only" {
		if err := packageCompat(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) != 5 {
		fmt.Fprintln(os.Stderr, "usage: package DIST VERSION COMMIT DATE | package --compat-only DIST")
		os.Exit(2)
	}
	if err := release(os.Args[1], os.Args[2], os.Args[3], os.Args[4]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
