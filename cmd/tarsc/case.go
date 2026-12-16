package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/TarsCloud/protoc/pkg/compiler"
	"github.com/TarsCloud/protoc/pkg/generator/testcase"
	"github.com/TarsCloud/protoc/pkg/parser"
)

func generateCases(args []string, stdout io.Writer) error {
	var inputs []string
	var dir, out string
	mode := testcase.Benchmark
	tree := parser.NewDiskSourceTree()
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, hasValue := strings.Cut(arg, "=")
		switch name {
		case "-h", "--help":
			_, err := fmt.Fprintln(stdout, "tars2case [--json | --web] [--dir=DIR] [--out=NAME] [-I DIR] INPUT.tars ...")
			return err
		case "--version":
			_, err := fmt.Fprintln(stdout, Version)
			return err
		case "--web":
			mode = testcase.Web
		case "--json":
			if mode != testcase.Web {
				mode = testcase.JSON
			}
		case "--dir", "--out", "-I", "--include":
			if !hasValue {
				i++
				if i >= len(args) {
					return fmt.Errorf("missing value for %s", name)
				}
				value = args[i]
			}
			if value == "" {
				return fmt.Errorf("empty value for %s", name)
			}
			switch name {
			case "--dir":
				dir = value
			case "--out":
				if filepath.Base(value) != value || strings.ContainsAny(value, "/\\:") {
					return fmt.Errorf("--out requires a basename")
				}
				out = value
			default:
				for _, path := range strings.Split(value, ";") {
					tree.MapPath("", path)
				}
			}
		default:
			if strings.HasPrefix(arg, "-I") {
				tree.MapPath("", arg[2:])
				continue
			}
			if strings.HasPrefix(arg, "-") || filepath.Ext(arg) != ".tars" {
				return fmt.Errorf("invalid argument %q", arg)
			}
			inputs = append(inputs, arg)
		}
	}
	if len(inputs) == 0 {
		return fmt.Errorf("expected at least one .tars file")
	}
	for _, input := range inputs {
		tree.MapPath("", filepath.Dir(input))
	}
	_, files, err := compiler.NewImporter(tree, parser.NewListErrorCollector()).Import(inputs...)
	if err != nil {
		return err
	}
	outputs := map[string][]byte{}
	var lines [][]byte
	for _, file := range files {
		for _, ns := range file.Document.Namespaces {
			for _, iface := range ns.Interfaces {
				generated, err := testcase.Generate(iface, mode)
				if err != nil {
					return err
				}
				for filename, data := range generated {
					if mode == testcase.Web {
						if dir == "" {
							lines = append(lines, data)
							continue
						}
						if out != "" {
							filename = out + ".json"
						}
					}
					// Match the historical last-writer behavior for repeated operation names.
					outputs[filename] = data
				}
			}
		}
	}
	if len(outputs) > 0 && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	for filename, data := range outputs {
		if err := os.WriteFile(filepath.Join(dir, filename), data, 0644); err != nil {
			return err
		}
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(stdout, string(line)); err != nil {
			return err
		}
	}
	return nil
}
