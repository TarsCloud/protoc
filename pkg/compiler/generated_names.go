package compiler

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/TarsCloud/protoc/pkg/ast"
)

// ValidateFlatNames checks dependencies as well as emitted files. A consumer
// cannot distinguish two upstream SDKs when both imports become e.g. Types.h.
func (r *GenerateRequest) ValidateFlatNames() error {
	if r.File == nil {
		return nil
	}
	// Two independent entry points may each depend on a different Types.tars.
	// Validate the union once, without pulling in unselected descriptors.
	inputs := r.PrimaryFiles
	if len(inputs) == 0 {
		inputs = []*FileDescriptor{r.File}
	} else if r.File != inputs[0] {
		return nil
	}
	names := map[string]string{}
	for _, input := range inputs {
		for _, file := range append([]*FileDescriptor{input}, input.TransitiveDeps...) {
			stem := strings.TrimSuffix(filepath.Base(file.Name), filepath.Ext(file.Name))
			key := strings.ToLower(stem)
			if other, ok := names[key]; ok && other != file.Name {
				return fmt.Errorf("conflicting outputs: %q and %q both map to basename %q; give dependencies distinct filenames and update includes", other, file.Name, stem)
			}
			names[key] = file.Name
		}
	}
	return nil
}

// HeaderGuard also distinguishes independently delivered headers that have
// the same basename but declare different modules. No build paths are used.
func HeaderGuard(lang, base string, doc *ast.Document) string {
	h := sha256.New()
	fmt.Fprint(h, base)
	for _, ns := range doc.Namespaces {
		fmt.Fprintf(h, "\x00%s", ns.Name)
	}
	return fmt.Sprintf("TARSC_%s_%X_H", lang, h.Sum(nil)[:16])
}

// CheckFieldNames validates the identifiers actually emitted by a backend.
func (r *GenerateRequest) CheckFieldNames(language string, transform func(string) string, reserved ...string) error {
	blocked := make(map[string]bool, len(reserved))
	for _, name := range reserved {
		blocked[name] = true
	}
	for _, ns := range r.Document.Namespaces {
		for _, s := range ns.Structs {
			seen := map[string]string{}
			for _, field := range s.Fields {
				name := field.Name
				if transform != nil {
					name = transform(name)
				}
				if blocked[name] {
					return fmt.Errorf("%s field %s::%s.%s conflicts with generated member %q; rename the field and preserve its tag", language, ns.Name, s.Name, field.Name, name)
				}
				if prior, ok := seen[name]; ok && prior != field.Name {
					return fmt.Errorf("%s fields %s::%s.%s and %s both map to %q", language, ns.Name, s.Name, prior, field.Name, name)
				}
				seen[name] = field.Name
			}
		}
	}
	return nil
}
