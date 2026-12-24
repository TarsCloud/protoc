/**
 * Tencent is pleased to support the open source community by making Tars available.
 *
 * Copyright (C) 2016THL A29 Limited, a Tencent company. All rights reserved.
 *
 * Licensed under the BSD 3-Clause License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 * https://opensource.org/licenses/BSD-3-Clause
 */

package parser

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
)

// ValidSourcePath rejects control characters before trimming or resolving paths.
func ValidSourcePath(name string) bool {
	return strings.IndexFunc(name, unicode.IsControl) < 0 && !strings.ContainsAny(name, "\u2028\u2029")
}

// ErrFileNotFound is returned by SourceTree.Open when a virtual path cannot be located.
var ErrFileNotFound = errors.New("source file not found")

// SourceTree mirrors google::protobuf::compiler::SourceTree, abstracting how virtual
// IDL paths are resolved to source file contents.
type SourceTree interface {
	// Open locates virtualPath and returns its file contents and canonical resolved path.
	Open(virtualPath string) (content []byte, resolvedPath string, err error)
}

type pathMapping struct {
	virtualPath string // slash-normalized prefix, "" means root search dir
	diskPath    string // OS filesystem directory
}

// DiskSourceTree mirrors google::protobuf::compiler::DiskSourceTree, mapping
// virtual import paths onto one or more filesystem directories.
type DiskSourceTree struct {
	mappings []pathMapping
	lastErr  string
}

// NewDiskSourceTree constructs an empty DiskSourceTree.
func NewDiskSourceTree() *DiskSourceTree {
	return &DiskSourceTree{}
}

// MapPath maps virtualPath ("" for search root, or a prefix like "common") to diskPath.
func (d *DiskSourceTree) MapPath(virtualPath, diskPath string) {
	vp := strings.Trim(strings.ReplaceAll(virtualPath, "\\", "/"), "/")
	dp := filepath.Clean(diskPath)
	d.mappings = append(d.mappings, pathMapping{
		virtualPath: vp,
		diskPath:    dp,
	})
}

// LastError returns the human-readable error message from the last failed lookup.
func (d *DiskSourceTree) LastError() string {
	return d.lastErr
}

// VirtualFileToDiskFile resolves a virtual import path to a concrete disk path.
func (d *DiskSourceTree) VirtualFileToDiskFile(virtualPath string) (string, bool) {
	d.lastErr = ""
	if !ValidSourcePath(virtualPath) {
		d.lastErr = "invalid virtual path"
		return "", false
	}
	if virtualPath == "" {
		d.lastErr = "empty virtual path"
		return "", false
	}

	cleaned := strings.ReplaceAll(virtualPath, "\\", "/")
	// Disallow directory traversal in virtual import paths unless it's a direct disk path
	if isUnsafeVirtualPath(cleaned) {
		d.lastErr = fmt.Sprintf("virtual path %q escapes search root", virtualPath)
		return "", false
	}
	cleaned = strings.TrimPrefix(path.Clean(cleaned), "/")

	for _, m := range d.mappings {
		var rel string
		if m.virtualPath == "" {
			rel = cleaned
		} else if cleaned == m.virtualPath {
			rel = ""
		} else if strings.HasPrefix(cleaned, m.virtualPath+"/") {
			rel = strings.TrimPrefix(cleaned, m.virtualPath+"/")
		} else {
			continue
		}

		candidate := m.diskPath
		if rel != "" {
			candidate = filepath.Join(m.diskPath, filepath.FromSlash(rel))
		}
		if !ValidSourcePath(candidate) {
			continue
		}
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			if abs, absErr := filepath.Abs(candidate); absErr == nil {
				return abs, true
			}
			return candidate, true
		}
	}

	d.lastErr = fmt.Sprintf("file not found in search paths: %s", virtualPath)
	return "", false
}

// DiskFileToVirtualFile maps a disk path back to its canonical virtual path using
// registered mappings. If another earlier mapping shadows the same virtual path with
// a different disk file, shadowingDiskFile is populated.
func (d *DiskSourceTree) DiskFileToVirtualFile(diskPath string) (virtualPath string, shadowingDiskFile string, ok bool) {
	absDisk, err := filepath.Abs(diskPath)
	if err != nil {
		absDisk = filepath.Clean(diskPath)
	}

	for _, m := range d.mappings {
		absRoot, err := filepath.Abs(m.diskPath)
		if err != nil {
			absRoot = filepath.Clean(m.diskPath)
		}
		rel, relErr := filepath.Rel(absRoot, absDisk)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}

		relSlash := filepath.ToSlash(rel)
		var vp string
		if m.virtualPath == "" {
			vp = relSlash
		} else if relSlash == "." {
			vp = m.virtualPath
		} else {
			vp = m.virtualPath + "/" + relSlash
		}
		vp = strings.TrimPrefix(path.Clean(vp), "./")

		// Check if an earlier mapping shadows this virtual path.
		if resolved, found := d.VirtualFileToDiskFile(vp); found {
			absResolved, _ := filepath.Abs(resolved)
			if absResolved != absDisk {
				return vp, absResolved, true
			}
		}
		return vp, "", true
	}

	return "", "", false
}

// Open resolves virtualPath through the mapped roots and reads its bytes.
func (d *DiskSourceTree) Open(virtualPath string) ([]byte, string, error) {
	if !ValidSourcePath(virtualPath) {
		return nil, "", fmt.Errorf("invalid source path %q", virtualPath)
	}
	if diskPath, ok := d.VirtualFileToDiskFile(virtualPath); ok {
		data, err := os.ReadFile(diskPath)
		if err != nil {
			d.lastErr = err.Error()
			return nil, "", err
		}
		return data, diskPath, nil
	}

	// Also allow opening an explicit existing disk file path directly when no mapping matched.
	if info, err := os.Stat(virtualPath); err == nil && !info.IsDir() {
		absPath, absErr := filepath.Abs(virtualPath)
		if absErr != nil {
			absPath = filepath.Clean(virtualPath)
		}
		data, readErr := os.ReadFile(absPath)
		if readErr != nil {
			d.lastErr = readErr.Error()
			return nil, "", readErr
		}
		return data, absPath, nil
	}

	return nil, "", fmt.Errorf("%w: %s", ErrFileNotFound, virtualPath)
}

func isUnsafeVirtualPath(p string) bool {
	if strings.HasPrefix(p, "/") {
		return true
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// MemorySourceTree is an in-memory SourceTree useful for unit tests and embedded compilers.
type MemorySourceTree struct {
	files map[string][]byte
}

// NewMemorySourceTree initializes a MemorySourceTree from a virtualPath -> source string map.
func NewMemorySourceTree(files map[string]string) *MemorySourceTree {
	m := &MemorySourceTree{
		files: make(map[string][]byte, len(files)),
	}
	for k, v := range files {
		m.AddFile(k, v)
	}
	return m
}

// AddFile registers or overwrites a virtual file in memory.
func (m *MemorySourceTree) AddFile(virtualPath, content string) {
	if !ValidSourcePath(virtualPath) {
		return
	}
	norm := normalizeVirtualPath(virtualPath)
	m.files[norm] = []byte(content)
}

// Open looks up virtualPath in memory and returns a copy of its contents.
func (m *MemorySourceTree) Open(virtualPath string) ([]byte, string, error) {
	if !ValidSourcePath(virtualPath) {
		return nil, "", fmt.Errorf("invalid source path %q", virtualPath)
	}
	norm := normalizeVirtualPath(virtualPath)
	if data, ok := m.files[norm]; ok {
		cp := make([]byte, len(data))
		copy(cp, data)
		return cp, norm, nil
	}
	return nil, "", fmt.Errorf("%w: %s", ErrFileNotFound, virtualPath)
}

func normalizeVirtualPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	p = strings.TrimPrefix(path.Clean(p), "./")
	return strings.TrimPrefix(p, "/")
}
