package node

import (
	"regexp"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

var reservedName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*::[A-Za-z_][A-Za-z0-9_]*$`)

// Compute the union for all explicit inputs so shared files have identical
// contents, independent of input order. Never prune the compiler's shared AST.
func minimalFile(req *compiler.GenerateRequest) (*compiler.FileDescriptor, error) {
	if req.Pool == nil {
		return nil, i18n.Errorf("minimal dependencies require a descriptor pool", "精简依赖需要描述符池")
	}
	keep := map[string]bool{}
	var pending []string
	mark := func(id string) {
		if !keep[id] {
			keep[id] = true
			pending = append(pending, id)
		}
	}
	if list := req.Options["r-reserved"]; list != "" {
		for _, name := range strings.Split(list, ";") {
			name = strings.TrimSpace(name)
			if !reservedName.MatchString(name) {
				return nil, i18n.Errorf("invalid --r-reserved member %q, expected Module::Member", "无效的 --r-reserved 成员 %q，应为 Module::Member", name)
			}
			mark(name)
		}
	}
	var visit func(ast.Type, string)
	visit = func(t ast.Type, ns string) {
		switch v := t.(type) {
		case *ast.CustomType:
			if v.Namespace != "" {
				ns = v.Namespace
			}
			mark(ns + "::" + v.TypeName_)
		case *ast.VectorType:
			visit(v.ElementType, ns)
		case *ast.MapType:
			visit(v.KeyType, ns)
			visit(v.ValueType, ns)
		}
	}
	roots := req.PrimaryFiles
	if len(roots) == 0 {
		roots = []*compiler.FileDescriptor{req.File}
	}
	for _, root := range roots {
		for _, ns := range root.Document.Namespaces {
			for _, s := range ns.Structs {
				mark(ns.Name + "::" + s.Name)
			}
			for _, c := range ns.Consts {
				mark(ns.Name + "::" + c.Name)
			}
			for _, e := range ns.Enums {
				mark(ns.Name + "::" + e.Name)
			}
			if req.BoolOption("client", false) || req.BoolOption("server", false) {
				for _, iface := range ns.Interfaces {
					for _, op := range iface.Operations {
						visit(op.ReturnType, ns.Name)
						for _, p := range op.Params {
							visit(p.Type, ns.Name)
						}
					}
				}
			}
		}
	}
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		ns, _, _ := strings.Cut(id, "::")
		if s := req.Pool.Structs[id]; s != nil {
			for _, f := range s.Fields {
				visit(f.Type, ns)
			}
		}
		if c := req.Pool.Consts[id]; c != nil {
			visit(c.Type, ns)
		}
	}
	views := map[*compiler.FileDescriptor]*compiler.FileDescriptor{}
	for _, dep := range req.File.TransitiveDeps {
		doc := *dep.Document
		doc.Namespaces = nil
		for _, ns := range dep.Document.Namespaces {
			n := *ns
			n.Structs, n.Enums, n.Consts, n.Interfaces = nil, nil, nil, nil
			prefix := ns.Name + "::"
			for _, s := range ns.Structs {
				if keep[prefix+s.Name] {
					n.Structs = append(n.Structs, s)
				}
			}
			for _, e := range ns.Enums {
				include := keep[prefix+e.Name]
				for _, m := range e.Members {
					include = include || keep[prefix+m.Name]
				}
				if include {
					n.Enums = append(n.Enums, e)
				}
			}
			for _, c := range ns.Consts {
				if keep[prefix+c.Name] {
					n.Consts = append(n.Consts, c)
				}
			}
			if len(n.Structs)+len(n.Enums)+len(n.Consts) > 0 {
				doc.Namespaces = append(doc.Namespaces, &n)
			}
		}
		if len(doc.Namespaces) > 0 {
			view := *dep
			view.Document = &doc
			views[dep] = &view
		}
	}
	root := *req.File
	views[req.File] = &root
	for orig, view := range views {
		view.TransitiveDeps = nil
		for _, dep := range orig.TransitiveDeps {
			if v := views[dep]; v != nil {
				view.TransitiveDeps = append(view.TransitiveDeps, v)
			}
		}
	}
	return &root, nil
}
