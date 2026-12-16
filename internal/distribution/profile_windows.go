package distribution

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

// A directory junction on NTFS needs no developer mode or symlink privilege.
// Both arguments are generated basenames. The user's home is never shell text.
func switchProfile(root, dir string) error {
	tmp, err := os.MkdirTemp(root, "switch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	name := filepath.Base(tmp)
	cmd := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", filepath.Join(name, "next"), filepath.Join("profiles", filepath.Base(dir)))
	cmd.Dir = root
	if err = cmd.Run(); err != nil {
		return err
	}
	bin := filepath.Join(root, "bin")
	old := filepath.Join(tmp, "old")
	err = os.Rename(bin, old)
	hadOld := err == nil
	if !hadOld && !os.IsNotExist(err) {
		return err
	}
	if err = os.Rename(filepath.Join(tmp, "next"), bin); err != nil && hadOld {
		return errors.Join(err, os.Rename(old, bin))
	}
	return err
}
