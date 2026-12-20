package output

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPublishFailureKeepsRegularFile(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "existing")
	if err := WriteFile(dest, []byte("original")); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("interrupted")
	err := Create(dest, func(w io.Writer) error {
		if _, err := io.WriteString(w, "partial"); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != "original" {
		t.Fatalf("original file changed: %q, %v", got, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("temporary file leaked: %v, %v", entries, err)
	}
}

func TestPublishPinsDirectoryThroughRename(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows locks directories with open handles")
	}
	root, other := t.TempDir(), t.TempDir()
	dir := filepath.Join(root, "out")
	moved := filepath.Join(root, "moved")
	err := Create(filepath.Join(dir, "data"), func(w io.Writer) error {
		if err := os.Rename(dir, moved); err != nil {
			return err
		}
		if err := os.Symlink(other, dir); err != nil {
			return err
		}
		_, err := io.WriteString(w, "data")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(moved, "data")); err != nil || string(data) != "data" {
		t.Fatalf("did not publish to pinned directory: %q, %v", data, err)
	}
	if entries, err := os.ReadDir(other); err != nil || len(entries) != 0 {
		t.Fatalf("publication followed replacement link: %v, %v", entries, err)
	}
}
