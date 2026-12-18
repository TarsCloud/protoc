package rust

import (
	"path/filepath"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

// Files become siblings in the consumer crate. Validate the selected graph,
// including modules supplied by a separate SDK, before emitting Rust.
type rustScope map[string]string

func rustName(name string) string { return escapeRustIdent(toSnakeCase(name)) }

func (s rustScope) add(name, scope string) error {
	key := rustName(name)
	if previous, ok := s[key]; ok && previous != name {
		return i18n.Errorf("conflicting outputs in Rust %s: %q and %q both map to %q", "Rust %s 输出冲突，%q 和 %q 都映射到 %q", scope, previous, name, key)
	}
	s[key] = name
	return nil
}

func validateNames(req *compiler.GenerateRequest) error {
	inputs := req.PrimaryFiles
	if len(inputs) == 0 && req.File != nil {
		inputs = []*compiler.FileDescriptor{req.File}
	}
	if len(inputs) == 0 || inputs[0] != req.File {
		return nil
	}
	files := rustScope{}
	seen := map[*compiler.FileDescriptor]bool{}
	for _, input := range inputs {
		for _, fd := range append([]*compiler.FileDescriptor{input}, input.TransitiveDeps...) {
			if seen[fd] {
				continue
			}
			seen[fd] = true
			base := strings.TrimSuffix(filepath.Base(fd.Name), filepath.Ext(fd.Name))
			if err := files.add(base, "file modules"); err != nil {
				return err
			}
			modules := rustScope{}
			for _, ns := range fd.Document.MergedNamespaces() {
				if err := modules.add(ns.Name, fd.Name); err != nil {
					return err
				}
				for _, s := range ns.Structs {
					fields := rustScope{}
					for _, f := range s.Fields {
						if err := fields.add(f.Name, ns.Name+"::"+s.Name); err != nil {
							return err
						}
					}
				}
				for _, iface := range ns.Interfaces {
					methods := rustScope{}
					for _, op := range iface.Operations {
						if err := methods.add(op.Name, iface.Name); err != nil {
							return err
						}
						params := rustScope{}
						for _, p := range op.Params {
							if err := params.add(p.Name, iface.Name+"."+op.Name); err != nil {
								return err
							}
						}
					}
				}
			}
		}
	}
	return nil
}
