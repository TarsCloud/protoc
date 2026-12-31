package compiler

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// SourceMarker identifies the generator and contributing inputs for diagnostics only.
// Existing markers never prevent regeneration. Relative paths keep IDs stable
// when moving a workspace or editing an IDL.
// Shared runtime files, package initializers and archives have no single owner.
func (r *GenerateRequest) SourceMarker(rel, comment string, owners ...*FileDescriptor) (string, error) {
	if r == nil || r.File == nil || r.OutputTarget == "" {
		return "", nil
	}
	target := r.OutputTarget
	switch strings.ToLower(filepath.Ext(target)) {
	case ".jar", ".zip":
		return "", nil
	}
	if _, err := ValidateOutputPath(rel, false); err != nil {
		return "", err
	}
	root, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if len(owners) == 0 {
		owners = []*FileDescriptor{r.File}
	}
	keys := make([]string, 0, len(owners))
	for _, fd := range owners {
		input := fd.DiskPath
		if fd.descriptorPath != "" {
			input = fd.descriptorPath
		}
		src, err := filepath.Abs(input)
		if err != nil {
			return "", err
		}
		// Different Windows drives or UNC shares have no relative path.
		// Hash the full source path in that case to distinguish same-name IDLs.
		key := src
		if strings.EqualFold(filepath.VolumeName(root), filepath.VolumeName(src)) {
			key, err = filepath.Rel(root, src)
			if err != nil {
				return "", err
			}
		}
		key = filepath.ToSlash(key)
		if fd.descriptorPath != "" {
			key = fmt.Sprintf("descriptor:%q:%q", key, fd.Name)
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	marker := fmt.Sprintf("%s tarsc source-id: %x", comment, sha256.Sum256([]byte(strings.Join(keys, "\x00"))))
	if r.Language != "" {
		marker += " " + r.Language
	}
	return marker + "\n", nil
}

func (r *GenerateRequest) WriteSource(ctx *GeneratorContext, rel string, data []byte) error {
	comment := "//"
	if filepath.Ext(rel) == ".py" {
		comment = "#"
	}
	marker, err := r.SourceMarker(rel, comment)
	if err != nil {
		return err
	}
	return ctx.WriteFile(rel, append([]byte(marker), data...))
}
