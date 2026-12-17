package swift

import "github.com/TarsCloud/protoc/pkg/compiler"

// Independent generation must agree with a whole-project invocation. Decide
// names from each defining file's own include graph, never from unrelated inputs.
func (g *Generator) prepareModels(req *compiler.GenerateRequest) {
	g.namespaced = req.BoolOption("namespaced", false)

	g.qualified = make(map[string]bool)
	g.split = make(map[string]bool)
	if req.File == nil {
		return
	}
	files := append([]*compiler.FileDescriptor{req.File}, req.File.TransitiveDeps...)
	for _, file := range files {
		seen := make(map[string]bool)
		for _, dep := range file.TransitiveDeps {
			for _, ns := range dep.Document.Namespaces {
				if file == req.File {
					g.split[ns.Name] = true
				}
				for _, e := range ns.Enums {
					seen[e.Name] = true
				}
				for _, s := range ns.Structs {
					seen[s.Name] = true
				}
			}
		}
		for _, ns := range file.Document.Namespaces {
			record := func(name string) {
				if seen[name] {
					g.qualified[ns.Name+"::"+name] = true
				}
				seen[name] = true
			}
			for _, e := range ns.Enums {
				record(e.Name)
			}
			for _, s := range ns.Structs {
				record(s.Name)
			}
		}
	}
}

func (g *Generator) modelName(module, name string) string {
	if g.namespaced || g.qualified[module+"::"+name] {
		return module + "_" + name
	}
	return name
}
