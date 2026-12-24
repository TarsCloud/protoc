// Package output publishes compiler artifacts relative to pinned directories.
package output

import (
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
)

// OpenDir creates the output directory without following repository symlinks.
func OpenDir(name string) (*os.Root, error) {
	return openDir(name, true)
}

func openDir(name string, create bool) (*os.Root, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	// macOS exposes its system temporary directories through these aliases.
	// Use the fixed physical paths, never a link target supplied by a project.
	if runtime.GOOS == "darwin" {
		for _, alias := range []string{"/tmp", "/var", "/etc"} {
			if abs == alias || strings.HasPrefix(abs, alias+"/") {
				abs = "/private" + abs
				break
			}
		}
	}
	volume := filepath.VolumeName(abs)
	root, err := os.OpenRoot(volume + string(filepath.Separator))
	if err != nil {
		return nil, err
	}
	return walk(root, abs[len(volume):], create)
}

// walk takes ownership of root. Check each component separately: os.Root
// alone allows links inside the tree. Match the opened directory against the
// original Lstat before performing any operation through it.
func walk(root *os.Root, path string, create bool) (*os.Root, error) {
	for _, name := range strings.Split(filepath.ToSlash(path), "/") {
		if name == "" || name == "." {
			continue
		}
		child, err := openChild(root, name, create)
		root.Close()
		if err != nil {
			return nil, err
		}
		root = child
	}
	return root, nil
}

func openChild(parent *os.Root, name string, create bool) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if create && errors.Is(err, fs.ErrNotExist) {
		if err := parent.Mkdir(name, 0755); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		info, err = parent.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, i18n.Errorf("unsafe output directory %q", "不安全的输出目录 %q", filepath.Join(parent.Name(), name))
	}
	child, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := child.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		child.Close()
		if err != nil {
			return nil, err
		}
		return nil, i18n.Errorf("output directory changed: %q", "输出目录已改变: %q", name)
	}
	return child, nil
}

func checkFile(dir *os.Root, name string) error {
	info, err := dir.Lstat(name)
	if err == nil && !info.Mode().IsRegular() {
		return i18n.Errorf("unsafe output file %q", "不安全的输出文件 %q", filepath.Join(dir.Name(), name))
	}
	return err
}

// OpenExisting reads ownership markers without following links in the output tree.
func OpenExisting(path string) (*os.File, error) {
	dir, err := openDir(filepath.Dir(path), false)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	name := filepath.Base(path)
	if err := checkFile(dir, name); err != nil {
		return nil, err
	}
	return dir.Open(name)
}

// WriteAt publishes one generated file beneath an already opened output root.
func WriteAt(root *os.Root, rel string, data []byte) error {
	if !filepath.IsLocal(rel) {
		return i18n.Errorf("invalid output path %q", "无效的输出路径 %q", rel)
	}
	start, err := root.OpenRoot(".")
	if err != nil {
		return err
	}
	dir, err := walk(start, filepath.Dir(rel), true)
	if err != nil {
		return err
	}
	defer dir.Close()
	return publish(dir, filepath.Base(rel), func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// WriteFile atomically replaces a regular file, creating its parent if needed.
func WriteFile(path string, data []byte) error {
	return Create(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// Create streams an artifact into a temporary file next to its destination.
func Create(path string, write func(io.Writer) error) error {
	dir, err := OpenDir(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return publish(dir, filepath.Base(path), write)
}

func publish(dir *os.Root, name string, write func(io.Writer) error) error {
	if err := checkFile(dir, name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	tmp := ".tarsc-out-" + rand.Text()
	f, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	err = write(f)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = dir.Rename(tmp, name)
	}
	if err != nil {
		_ = dir.Remove(tmp)
	}
	return err
}
