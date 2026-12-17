package compiler

import (
	"strings"
	"testing"
)

func TestArchivePathHierarchy(t *testing.T) {
	for _, paths := range [][2]string{{"dir", "DIR/sub/file"}, {"dir/sub/file", "Dir"}} {
		ctx := NewGeneratorContext(false)
		if err := ctx.WriteFile(paths[0], nil); err != nil {
			t.Fatal(err)
		}
		if err := ctx.WriteFile(paths[1], nil); err == nil || !strings.Contains(err.Error(), "output path conflict") {
			t.Fatal(paths, err)
		}
	}
}
