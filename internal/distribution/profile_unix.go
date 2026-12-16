//go:build !windows

package distribution

import (
	"os"
	"path/filepath"
)

func switchProfile(root, dir string) error {
	tmp, err := os.MkdirTemp(root, ".switch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	link := filepath.Join(tmp, "bin")
	if err = os.Symlink(dir, link); err != nil {
		return err
	}
	return os.Rename(link, filepath.Join(root, "bin"))
}
