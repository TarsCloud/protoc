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

package compiler

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// InsertionPointPrefix is the marker token used for insertion points in generated files,
// mirroring protoc's `@@protoc_insertion_point(NAME)`.
const InsertionPointPrefix = "@@tarsc_insertion_point("

// GeneratorContext mirrors google::protobuf::compiler::GeneratorContext.
// It buffers generated files in memory, enforces path-traversal security checks,
// supports @@tarsc_insertion_point(NAME) splicing, tracks exact generated paths,
// and atomically flushes output to either a directory or a .zip/.jar archive.
type GeneratorContext struct {
	mu              sync.Mutex
	allowPathEscape bool
	files           map[string][]byte
	order           []string
	folded          map[string]string
	directories     map[string]string
}

// NewGeneratorContext creates a new in-memory GeneratorContext.
// When allowPathEscape is false (the default), relative paths containing `..`
// or absolute paths are rejected to prevent output directory escape.
func NewGeneratorContext(allowPathEscape bool) *GeneratorContext {
	return &GeneratorContext{
		allowPathEscape: allowPathEscape,
		files:           make(map[string][]byte),
		folded:          make(map[string]string),
		directories:     make(map[string]string),
	}
}

// ValidateOutputPath checks that relPath is a safe relative output path unless
// allowPathEscape is true. Returns the slash-normalized relative path.
func ValidateOutputPath(relPath string, allowPathEscape bool) (string, error) {
	if strings.TrimSpace(relPath) == "" {
		return "", fmt.Errorf("output file path cannot be empty")
	}

	normalized := strings.ReplaceAll(relPath, "\\", "/")
	if !allowPathEscape {
		if strings.HasPrefix(normalized, "/") || filepath.IsAbs(relPath) {
			return "", fmt.Errorf("output path %q must be relative (pass --unsafe_allow_out_dir_escape to override)", relPath)
		}
		// Reject Windows drive letter paths like C:/foo
		if len(normalized) >= 2 && ((normalized[0] >= 'a' && normalized[0] <= 'z') || (normalized[0] >= 'A' && normalized[0] <= 'Z')) && normalized[1] == ':' {
			return "", fmt.Errorf("output path %q must be relative (pass --unsafe_allow_out_dir_escape to override)", relPath)
		}
		for _, seg := range strings.Split(normalized, "/") {
			if seg == ".." {
				return "", fmt.Errorf("output path %q attempts directory traversal via '..' (pass --unsafe_allow_out_dir_escape to override)", relPath)
			}
		}
		cleaned := path.Clean(normalized)
		if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
			return "", fmt.Errorf("invalid output path %q", relPath)
		}
		return cleaned, nil
	}

	cleaned := path.Clean(normalized)
	if cleaned == "." {
		return "", fmt.Errorf("invalid output path %q", relPath)
	}
	return cleaned, nil
}

// WriteFile buffers the full contents of relPath in memory.
func (c *GeneratorContext) WriteFile(relPath string, data []byte) error {
	cleanPath, err := ValidateOutputPath(relPath, c.allowPathEscape)
	if err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// Archives must also be safe to extract on case-insensitive hosts.
	key := strings.ToLower(cleanPath)
	if prior, ok := c.folded[key]; ok && prior != cleanPath {
		return fmt.Errorf("conflicting outputs: %q and %q differ only in case", prior, cleanPath)
	}
	if child, ok := c.directories[key]; ok {
		return fmt.Errorf("output path conflict: file %q is a parent of %q", cleanPath, child)
	}
	for dir := path.Dir(key); dir != path.Dir(dir); dir = path.Dir(dir) {
		if file, ok := c.folded[dir]; ok {
			return fmt.Errorf("output path conflict: file %q is a parent of %q", file, cleanPath)
		}
	}
	if prior, ok := c.files[cleanPath]; ok && !bytes.Equal(prior, data) {
		return fmt.Errorf("conflicting outputs for %q", cleanPath)
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	c.files[cleanPath] = cp
	if _, ok := c.folded[key]; !ok {
		c.folded[key] = cleanPath
		for dir := path.Dir(key); dir != path.Dir(dir); dir = path.Dir(dir) {
			c.directories[dir] = cleanPath
		}
		c.order = append(c.order, cleanPath)
	}
	return nil
}

// Open opens a virtual file for writing and commits its buffer on Close().
func (c *GeneratorContext) Open(relPath string) (io.WriteCloser, error) {
	cleanPath, err := ValidateOutputPath(relPath, c.allowPathEscape)
	if err != nil {
		return nil, err
	}
	return &contextWriter{
		ctx:     c,
		relPath: cleanPath,
	}, nil
}

// OpenForInsert opens a virtual writer whose contents will be spliced directly above
// the `@@tarsc_insertion_point(<insertionPoint>)` marker in `relPath` upon Close().
func (c *GeneratorContext) OpenForInsert(relPath, insertionPoint string) (io.WriteCloser, error) {
	cleanPath, err := ValidateOutputPath(relPath, c.allowPathEscape)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(insertionPoint) == "" {
		return nil, fmt.Errorf("insertion point name cannot be empty for %q", cleanPath)
	}
	return &contextWriter{
		ctx:            c,
		relPath:        cleanPath,
		insertionPoint: insertionPoint,
	}, nil
}

// Insert splices data directly above the line containing `@@tarsc_insertion_point(<insertionPoint>)`
// in the previously generated file `relPath`, preserving the marker line's leading indentation.
func (c *GeneratorContext) Insert(relPath, insertionPoint string, data []byte) error {
	cleanPath, err := ValidateOutputPath(relPath, c.allowPathEscape)
	if err != nil {
		return err
	}
	if strings.TrimSpace(insertionPoint) == "" {
		return fmt.Errorf("insertion point name cannot be empty for %q", cleanPath)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	existing, ok := c.files[cleanPath]
	if !ok {
		return fmt.Errorf("cannot insert at %q: target file %q has not been generated", insertionPoint, cleanPath)
	}

	updated, err := spliceInsertionPoint(existing, insertionPoint, data)
	if err != nil {
		return fmt.Errorf("file %q: %w", cleanPath, err)
	}
	c.files[cleanPath] = updated
	return nil
}

// spliceInsertionPoint locates the line containing `@@tarsc_insertion_point(NAME)` and
// inserts content immediately before that line, applying the marker line's leading
// whitespace indentation to each non-empty inserted line (matching protoc semantics).
func spliceInsertionPoint(existing []byte, insertionPoint string, content []byte) ([]byte, error) {
	marker := InsertionPointPrefix + insertionPoint + ")"
	text := string(existing)
	idx := strings.Index(text, marker)
	if idx < 0 {
		return nil, fmt.Errorf("insertion point %q (%s) not found", insertionPoint, marker)
	}

	// Find the start of the line containing the marker.
	lineStart := strings.LastIndexByte(text[:idx], '\n') + 1
	linePrefix := text[lineStart:idx]

	// Extract leading whitespace (spaces/tabs) from lineStart.
	indentEnd := 0
	for indentEnd < len(linePrefix) && (linePrefix[indentEnd] == ' ' || linePrefix[indentEnd] == '\t') {
		indentEnd++
	}
	indent := linePrefix[:indentEnd]

	// Indent inserted content and ensure it terminates with a newline.
	inserted := string(content)
	if inserted != "" {
		if !strings.HasSuffix(inserted, "\n") {
			inserted += "\n"
		}
		if indent != "" {
			lines := strings.Split(inserted, "\n")
			var b strings.Builder
			for i, line := range lines {
				if i == len(lines)-1 && line == "" {
					break
				}
				if line != "" {
					b.WriteString(indent)
					b.WriteString(line)
				}
				b.WriteByte('\n')
			}
			inserted = b.String()
		}
	}

	var out bytes.Buffer
	out.Grow(len(text) + len(inserted))
	out.WriteString(text[:lineStart])
	out.WriteString(inserted)
	out.WriteString(text[lineStart:])
	return out.Bytes(), nil
}

// Files returns a defensive copy of all generated virtual files.
func (c *GeneratorContext) Files() map[string][]byte {
	c.mu.Lock()
	defer c.mu.Unlock()

	out := make(map[string][]byte, len(c.files))
	for k, v := range c.files {
		cp := make([]byte, len(v))
		copy(cp, v)
		out[k] = cp
	}
	return out
}

// FileList returns a sorted list of all generated relative file paths.
func (c *GeneratorContext) FileList() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	out := make([]string, 0, len(c.files))
	for k := range c.files {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// FileCount returns the exact number of unique generated files in this context.
func (c *GeneratorContext) FileCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.files)
}

// Flush writes all buffered files either to a .zip/.jar archive (when outTarget ends
// with .zip or .jar, case-insensitive) or atomically into a target directory.
func (c *GeneratorContext) Flush(outTarget string) error {
	lower := strings.ToLower(outTarget)
	if strings.HasSuffix(lower, ".zip") || strings.HasSuffix(lower, ".jar") {
		return c.FlushToZip(outTarget)
	}
	return c.FlushToDir(outTarget)
}

// FlushToDir atomically writes every buffered file under outDir using temp files + rename.
func (c *GeneratorContext) FlushToDir(outDir string) error {
	c.mu.Lock()
	snapshot := make(map[string][]byte, len(c.files))
	paths := make([]string, 0, len(c.files))
	for k, v := range c.files {
		cp := make([]byte, len(v))
		copy(cp, v)
		snapshot[k] = cp
		paths = append(paths, k)
	}
	c.mu.Unlock()

	sort.Strings(paths)

	if err := os.MkdirAll(outDir, 0755); err != nil {
		return fmt.Errorf("create output directory %q: %w", outDir, err)
	}

	absOutDir, err := filepath.Abs(outDir)
	if err != nil {
		absOutDir = filepath.Clean(outDir)
	}

	for _, rel := range paths {
		var destPath string
		if c.allowPathEscape && filepath.IsAbs(rel) {
			destPath = filepath.Clean(rel)
		} else {
			destPath = filepath.Join(absOutDir, filepath.FromSlash(rel))
		}

		// Defense-in-depth check against escape after filepath.Join.
		if !c.allowPathEscape {
			relCheck, relErr := filepath.Rel(absOutDir, destPath)
			if relErr != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
				return fmt.Errorf("output path %q escapes output directory %q", rel, outDir)
			}
		}

		if err := atomicWriteFile(destPath, snapshot[rel], 0644); err != nil {
			return fmt.Errorf("write %q: %w", destPath, err)
		}
	}
	return nil
}

// FlushToZip atomically writes all buffered files into a .zip or .jar archive.
func (c *GeneratorContext) FlushToZip(zipPath string) error {
	c.mu.Lock()
	snapshot := make(map[string][]byte, len(c.files))
	paths := make([]string, 0, len(c.files))
	for k, v := range c.files {
		cp := make([]byte, len(v))
		copy(cp, v)
		snapshot[k] = cp
		paths = append(paths, k)
	}
	c.mu.Unlock()

	sort.Strings(paths)

	parentDir := filepath.Dir(zipPath)
	if parentDir != "" && parentDir != "." {
		if err := os.MkdirAll(parentDir, 0755); err != nil {
			return fmt.Errorf("create archive directory %q: %w", parentDir, err)
		}
	}

	tmpFile, err := os.CreateTemp(parentDir, ".tarsc-zip-*")
	if err != nil {
		return fmt.Errorf("create temp zip file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	zw := zip.NewWriter(tmpFile)
	// Use a deterministic timestamp for reproducible archive builds.
	fixedTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, rel := range paths {
		hdr := &zip.FileHeader{
			Name:     strings.TrimPrefix(rel, "/"),
			Method:   zip.Deflate,
			Modified: fixedTime,
		}
		hdr.SetMode(0644)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			_ = zw.Close()
			_ = tmpFile.Close()
			return fmt.Errorf("create zip entry %q: %w", rel, err)
		}
		if _, err := w.Write(snapshot[rel]); err != nil {
			_ = zw.Close()
			_ = tmpFile.Close()
			return fmt.Errorf("write zip entry %q: %w", rel, err)
		}
	}

	if err := zw.Close(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("finalize zip %q: %w", zipPath, err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp zip %q: %w", tmpPath, err)
	}
	if err := os.Chmod(tmpPath, 0644); err != nil {
		return fmt.Errorf("chmod zip %q: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, zipPath); err != nil {
		return fmt.Errorf("rename zip to %q: %w", zipPath, err)
	}
	cleanup = false
	return nil
}

func atomicWriteFile(destPath string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tarsc-out-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, perm); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

type contextWriter struct {
	ctx            *GeneratorContext
	relPath        string
	insertionPoint string
	buf            bytes.Buffer
	closed         bool
}

func (w *contextWriter) Write(p []byte) (int, error) {
	if w.closed {
		return 0, fmt.Errorf("write to closed GeneratorContext writer for %q", w.relPath)
	}
	return w.buf.Write(p)
}

func (w *contextWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	if w.insertionPoint != "" {
		return w.ctx.Insert(w.relPath, w.insertionPoint, w.buf.Bytes())
	}
	return w.ctx.WriteFile(w.relPath, w.buf.Bytes())
}
