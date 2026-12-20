package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	artifact "github.com/TarsCloud/protoc/internal/output"
	"github.com/TarsCloud/protoc/pkg/compiler"
	"github.com/TarsCloud/protoc/pkg/parser"
)

// Merge follows IDL include edges, not basenames. Emit each file once, after
// its dependencies, preserving comments and the legacy CRLF output format.
func merge(args []string, stdout io.Writer, lang i18n.Language) error {
	var output string
	var roots, includes []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--version":
			return NewCLI().WriteVersionIn(stdout, string(lang))
		case arg == "--help" || arg == "-h":
			_, err := fmt.Fprintln(stdout, lang.Text("Usage: ", "用法: ")+"tarsmerge [-I DIR] [--out=FILE] INPUT.tars ... [--lang=en|zh]")
			return err
		case strings.HasPrefix(arg, "-I"):
			dir := strings.TrimPrefix(strings.TrimPrefix(arg, "-I"), "=")
			if arg == "-I" && i+1 < len(args) {
				i++
				dir = args[i]
			}
			if dir == "" {
				return i18n.Errorf("missing -I directory", "-I 缺少目录")
			}
			includes = append(includes, dir)
		case arg == "--out" || strings.HasPrefix(arg, "--out="):
			if arg == "--out" {
				i++
				if i >= len(args) {
					return i18n.Errorf("missing --out path", "--out 缺少路径")
				}
				output = args[i]
			} else {
				output = strings.TrimPrefix(arg, "--out=")
			}
			if output == "" {
				return i18n.Errorf("empty --out path", "--out 路径为空")
			}
		case strings.HasPrefix(arg, "-") || filepath.Ext(arg) != ".tars":
			return i18n.Errorf("invalid tarsmerge argument %q", "无效的 tarsmerge 参数 %q", arg)
		default:
			roots = append(roots, arg)
		}
	}
	if len(roots) == 0 {
		return i18n.Errorf("expected at least one .tars file", "请至少指定一个 .tars 文件")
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
				return i18n.Errorf("cyclic include: %s", "循环包含: %s", path)
			}
			return nil
		}
		seen[path] = false
		p := parser.NewParser(string(data), path, nil)
		p.SetErrorCollector(parser.WithLanguage(parser.NewListErrorCollector(), string(lang)))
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
					return i18n.Errorf("invalid include position in %s", "%s 中的 include 位置无效", path)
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
				return i18n.Errorf("merge output would overwrite an input", "合并结果会覆盖输入文件")
			}
		}
	}
	if seen[path] {
		return i18n.Errorf("merge output would overwrite an input", "合并结果会覆盖输入文件")
	}
	return artifact.WriteFile(path, buf.Bytes())
}
