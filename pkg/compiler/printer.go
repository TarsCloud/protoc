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
	"bytes"
	"fmt"
	"io"
	"strings"
)

// Printer is a structured, indentation-aware code writer with $var$ substitution,
// mirroring google::protobuf::io::Printer.
type Printer struct {
	w          io.Writer
	buf        *bytes.Buffer
	indentStr  string
	indent     int
	atLineHead bool
	vars       map[string]string
	err        error
}

// NewPrinter creates a Printer writing to w with the given indentation unit (default "    " if empty).
func NewPrinter(w io.Writer, indentStr string) *Printer {
	if indentStr == "" {
		indentStr = "    "
	}
	return &Printer{
		w:          w,
		indentStr:  indentStr,
		atLineHead: true,
		vars:       make(map[string]string),
	}
}

// NewBufferPrinter creates a Printer backed by an in-memory bytes.Buffer.
func NewBufferPrinter(indentStr string) *Printer {
	buf := &bytes.Buffer{}
	p := NewPrinter(buf, indentStr)
	p.buf = buf
	return p
}

// Indent increases the indentation depth by one level.
func (p *Printer) Indent() {
	p.indent++
}

// Outdent decreases the indentation depth by one level (clamped at 0).
func (p *Printer) Outdent() {
	if p.indent > 0 {
		p.indent--
	}
}

// WithIndent runs fn at one additional indentation level and automatically outdents afterward.
func (p *Printer) WithIndent(fn func()) {
	p.Indent()
	defer p.Outdent()
	fn()
}

// SetVar binds a persistent template variable usable as $key$ in subsequent Print/Println calls.
func (p *Printer) SetVar(key, value string) {
	p.vars[key] = value
}

// SetVars merges a map of persistent template variables.
func (p *Printer) SetVars(vars map[string]string) {
	for k, v := range vars {
		p.vars[k] = v
	}
}

// Print expands $var$ placeholders using kv pairs (falling back to bound vars, with $$ -> $)
// and writes the resulting text with automatic indentation at line starts.
func (p *Printer) Print(template string, kv ...string) {
	if p.err != nil {
		return
	}
	expanded, err := p.expand(template, kv...)
	if err != nil {
		p.err = err
		return
	}
	p.writeIndented(expanded)
}

// Println behaves like Print followed by a trailing newline.
func (p *Printer) Println(template string, kv ...string) {
	if template == "" && len(kv) == 0 {
		p.BlankLine()
		return
	}
	p.Print(template+"\n", kv...)
}

// PrintRaw writes text directly with indentation but without $var$ substitution.
func (p *Printer) PrintRaw(text string) {
	if p.err != nil {
		return
	}
	p.writeIndented(text)
}

// BlankLine writes an empty newline without emitting trailing indentation whitespace.
func (p *Printer) BlankLine() {
	if p.err != nil {
		return
	}
	if _, err := io.WriteString(p.w, "\n"); err != nil {
		p.err = err
		return
	}
	p.atLineHead = true
}

// EmitInsertionPoint writes a standard insertion point marker line at the current indent,
// e.g. EmitInsertionPoint("//", "class_scope") -> `    // @@tarsc_insertion_point(class_scope)\n`.
func (p *Printer) EmitInsertionPoint(commentPrefix, name string) {
	if commentPrefix == "" {
		commentPrefix = "//"
	}
	p.PrintRaw(fmt.Sprintf("%s %s%s)\n", commentPrefix, InsertionPointPrefix, name))
}

// Bytes returns the buffered bytes when created via NewBufferPrinter (nil otherwise).
func (p *Printer) Bytes() []byte {
	if p.buf == nil {
		return nil
	}
	return p.buf.Bytes()
}

// String returns the buffered text when created via NewBufferPrinter.
func (p *Printer) String() string {
	if p.buf == nil {
		return ""
	}
	return p.buf.String()
}

// Err returns the first sticky write or template error encountered by the Printer.
func (p *Printer) Err() error {
	return p.err
}

func (p *Printer) expand(template string, kv ...string) (string, error) {
	if len(kv)%2 != 0 {
		return "", fmt.Errorf("printer: odd number of key/value arguments (%d)", len(kv))
	}
	var local map[string]string
	if len(kv) > 0 {
		local = make(map[string]string, len(kv)/2)
		for i := 0; i < len(kv); i += 2 {
			local[kv[i]] = kv[i+1]
		}
	}

	if !strings.ContainsRune(template, '$') {
		return template, nil
	}

	var sb strings.Builder
	sb.Grow(len(template))
	for i := 0; i < len(template); {
		if template[i] != '$' {
			sb.WriteByte(template[i])
			i++
			continue
		}
		// Find closing '$'
		end := strings.IndexByte(template[i+1:], '$')
		if end < 0 {
			return "", fmt.Errorf("printer: unclosed '$' placeholder in template %q", template)
		}
		if end == 0 {
			// Escaped "$$" -> literal "$"
			sb.WriteByte('$')
			i += 2
			continue
		}
		varName := template[i+1 : i+1+end]
		if local != nil {
			if val, ok := local[varName]; ok {
				sb.WriteString(val)
				i += end + 2
				continue
			}
		}
		if val, ok := p.vars[varName]; ok {
			sb.WriteString(val)
			i += end + 2
			continue
		}
		return "", fmt.Errorf("printer: undefined variable $%s$", varName)
	}
	return sb.String(), nil
}

func (p *Printer) writeIndented(text string) {
	indentPrefix := ""
	if p.indent > 0 {
		indentPrefix = strings.Repeat(p.indentStr, p.indent)
	}
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if ch == '\n' {
			if _, err := io.WriteString(p.w, "\n"); err != nil {
				p.err = err
				return
			}
			p.atLineHead = true
			continue
		}
		if p.atLineHead && indentPrefix != "" {
			if _, err := io.WriteString(p.w, indentPrefix); err != nil {
				p.err = err
				return
			}
		}
		p.atLineHead = false
		if _, err := p.w.Write([]byte{ch}); err != nil {
			p.err = err
			return
		}
	}
}
