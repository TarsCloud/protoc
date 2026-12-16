package distribution

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type receipt struct {
	SHA     string   `json:"sha256"`
	Aliases []string `json:"aliases"`
}

func same(a, b string) bool {
	first, e1 := os.Stat(a)
	second, e2 := os.Stat(b)
	return e1 == nil && e2 == nil && os.SameFile(first, second)
}

func validAlias(name string) bool {
	switch name {
	case "tars2case", "tarsmerge", "tars2cpp", "tars2node", "tars2android", "tars2c", "tars2cs", "tars2oc", "tars2py", "tars2python", "tars2go":
		return true
	}
	return false
}

func targets(dir string, aliases []string) ([]string, error) {
	exe := Exe(Host())
	files := []string{filepath.Join(dir, exe)}
	seen := make(map[string]bool)
	for _, name := range aliases {
		if !validAlias(name) {
			return nil, errors.New("invalid alias in installation receipt")
		}
		if !seen[name] {
			files = append(files, filepath.Join(dir, name+filepath.Ext(exe)))
			seen[name] = true
		}
	}
	return files, nil
}

func install(dir, src, expected string, aliases []string) error {
	files, err := targets(dir, aliases)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	stage := filepath.Join(tmp, Exe(Host()))
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if Sum(data) != expected {
		return errors.New("installed compiler SHA256 mismatch")
	}
	if err = os.WriteFile(stage, data, 0755); err != nil {
		return err
	}
	// Publish complete files without replacing even dangling symlinks.
	marker := filepath.Join(tmp, ".tarsc-installed")
	raw, err := json.Marshal(receipt{expected, append([]string{}, aliases...)})
	if err != nil {
		return err
	}
	if err = os.WriteFile(marker, raw, 0644); err != nil {
		return err
	}
	paths := append(files, filepath.Join(dir, ".tarsc-installed"))
	for i, path := range paths {
		source := stage
		if i == len(files) {
			source = marker
		}
		if err = os.Link(source, path); err != nil {
			for _, created := range paths[:i] {
				if same(stage, created) {
					os.Remove(created)
				}
			}
			return err
		}
	}
	return nil
}

func regular(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func uninstall(dir, expected string) error {
	marker := filepath.Join(dir, ".tarsc-installed")
	if !regular(marker) {
		return fmt.Errorf("unmanaged installation: %s", dir)
	}
	raw, err := os.ReadFile(marker)
	if err != nil {
		return err
	}
	// Legacy installers used either a bare SHA-256 or a JSON receipt.
	record := receipt{SHA: string(raw)}
	if record.SHA != expected {
		record = receipt{}
		if json.Unmarshal(raw, &record) != nil || record.SHA != expected {
			return fmt.Errorf("wrong lock or invalid receipt: %s", marker)
		}
	}
	files, err := targets(dir, record.Aliases)
	if err != nil {
		return err
	}
	if !matches(files[0], expected) {
		return fmt.Errorf("unmanaged or modified compiler: %s", files[0])
	}
	for _, path := range files {
		if !regular(path) || !same(files[0], path) {
			return fmt.Errorf("unmanaged or modified compiler or alias: %s", path)
		}
	}
	for i := len(files) - 1; i >= 0; i-- {
		if err = os.Remove(files[i]); err != nil {
			return err
		}
	}
	return os.Remove(marker)
}
