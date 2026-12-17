package jvm

import (
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

// Constants owns the single Java interface or Kotlin object per module.
type Constants struct {
	req    *compiler.GenerateRequest
	owners map[string][]*compiler.FileDescriptor
}

// Marker uses all contributors for a constants file. For a model or
// interface helper pass an empty module to use the current source alone.
func (c Constants) Marker(module, path string) (string, error) {
	if c.req == nil {
		return "", nil
	}
	return c.req.SourceMarker(path, "//", c.owners[module]...)
}

// Prepare resolves literals before combining them. Only the first contributing
// file emits the constants, and only explicitly selected files contribute.
func Prepare(req *compiler.GenerateRequest) (*ast.Document, Constants, error) {
	c := Constants{req, make(map[string][]*compiler.FileDescriptor)}
	doc, err := req.ResolvedDocument(false)
	if err != nil {
		return nil, c, err
	}
	doc.Namespaces = doc.MergedNamespaces()
	for _, ns := range doc.Namespaces {
		if len(ns.Consts) == 0 || len(req.PrimaryFiles) < 2 {
			continue
		}
		for _, fd := range req.PrimaryFiles {
			for _, other := range fd.Document.Namespaces {
				if other.Name != ns.Name || len(other.Consts) == 0 {
					continue
				}
				owners := c.owners[ns.Name]
				if len(owners) == 0 && fd != req.File {
					ns.Consts = nil
					break
				}
				if len(owners) == 0 || owners[len(owners)-1] != fd {
					c.owners[ns.Name] = append(owners, fd)
				}
				if fd != req.File {
					resolved, err := req.ResolvedNamespace(&ast.Namespace{Name: ns.Name, Consts: other.Consts})
					if err != nil {
						return nil, c, err
					}
					ns.Consts = append(ns.Consts, resolved.Consts...)
				}
			}
			if len(ns.Consts) == 0 {
				break
			}
		}
	}
	return doc, c, nil
}
