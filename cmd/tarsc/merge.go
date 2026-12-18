package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/TarsCloud/protoc/pkg/compiler"
	"github.com/TarsCloud/protoc/pkg/parser"
)

// Merge follows IDL include edges, not basenames. Emit each file once, after
// its dependencies, preserving comments and the legacy CRLF output format.
func merge(args []string, stdout io.Writer) error {
	var output string
	var roots, includes []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--version":
			return NewCLI().WriteVersion(stdout)
		case arg == "--help" || arg == "-h":
			_, err := fmt.Fprintln(stdout, "tarsmerge [-I DIR] [--out=FILE] INPUT.tars ...")
			return err
		case strings.HasPrefix(arg, "-I"):
			dir := strings.TrimPrefix(strings.TrimPrefix(arg, "-I"), "=")
			if arg == "-I" && i+1 < len(args) {
				i++
				dir = args[i]
			}
			if dir == "" {
				return errors.New("missing -I directory")
			}
			includes = append(includes, dir)
		case arg == "--out" || strings.HasPrefix(arg, "--out="):
			if arg == "--out" {
				i++
				if i >= len(args) {
					return errors.New("missing --out path")
				}
				output = args[i]
			} else {
				output = strings.TrimPrefix(arg, "--out=")
			}
			if output == "" {
				return errors.New("empty --out path")
			}
		case strings.HasPrefix(arg, "-") || filepath.Ext(arg) != ".tars":
			return fmt.Errorf("invalid tarsmerge argument %q", arg)
		default:
			roots = append(roots, arg)
		}
	}
	if len(roots) == 0 {
		return errors.New("expected at least one .tars file")
	}
	tree, err := compiler.InputTree(roots, includes, nil)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var buf bytes.Buffer
	importer := compiler.NewImporter(tree, nil)
	var visit func(string, string) error
	visit = func(name, parent string) error {
		data, path, _, err := importer.OpenSource(name, parent)
		if err != nil {
			return err
		}
		if done, ok := seen[path]; ok {
			if !done {
				return fmt.Errorf("cyclic include: %s", path)
			}
			return nil
		}
		seen[path] = false
		p := parser.NewParser(string(data), path, nil)
		p.SetSkipIncludeLoads(true)
		doc, err := p.Parse()
		if err != nil {
			return err
		}
		lines := bytes.SplitAfter(data, []byte("\n"))
		omit := map[int]bool{}
		for _, inc := range doc.IncludeDecls {
			child := strings.Trim(inc.Path, "\"")
			if err := visit(child, filepath.Dir(path)); err != nil {
				return err
			}
			for n := inc.Span.StartLine; n <= inc.Span.EndLine; n++ {
				line := lines[n-1]
				start, end := 0, len(bytes.TrimRight(line, "\r\n"))
				if n == inc.Span.StartLine {
					start = inc.Span.StartCol - 1
				}
				if n == inc.Span.EndLine {
					end = inc.Span.EndCol
				}
				if start < 0 || end < start || end > len(line) {
					return fmt.Errorf("invalid include position in %s", path)
				}
				for j := start; j < end; j++ {
					line[j] = ' '
				}
				omit[n] = len(bytes.TrimSpace(line)) == 0
			}
		}
		for n, line := range lines {
			if len(line) > 0 && !omit[n+1] {
				buf.Write(bytes.TrimRight(line, "\r\n"))
				buf.WriteString("\r\n")
			}
		}
		seen[path] = true
		return nil
	}
	for _, name := range roots {
		if err := visit(name, ""); err != nil {
			return err
		}
	}
	if output == "" {
		_, err := buf.WriteTo(stdout)
		return err
	}
	path, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	if target, err := os.Stat(path); err == nil {
		for source := range seen {
			if info, err := os.Stat(source); err == nil && os.SameFile(info, target) {
				return errors.New("merge output would overwrite an input")
			}
		}
	}
	if seen[path] {
		return errors.New("merge output would overwrite an input")
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}
