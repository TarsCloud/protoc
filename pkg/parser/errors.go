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

package parser

import (
	"fmt"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
)

// Severity classifies compiler diagnostics into errors or warnings.
type Severity int

const (
	SeverityError Severity = iota
	SeverityWarning
)

func (s Severity) String() string {
	switch s {
	case SeverityWarning:
		return "warning"
	default:
		return "error"
	}
}

// Diagnostic represents a single error or warning with source position.
type Diagnostic struct {
	Severity Severity
	File     string
	Line     int
	Column   int
	Message  string
}

func (d Diagnostic) String() string {
	var loc string
	switch {
	case d.File != "" && d.Line > 0 && d.Column > 0:
		loc = fmt.Sprintf("%s:%d:%d", d.File, d.Line, d.Column)
	case d.File != "" && d.Line > 0:
		loc = fmt.Sprintf("%s:%d", d.File, d.Line)
	case d.File != "":
		loc = d.File
	}
	if loc != "" {
		return fmt.Sprintf("%s: %s: %s", loc, d.Severity, d.Message)
	}
	return fmt.Sprintf("%s: %s", d.Severity, d.Message)
}

// ErrorCollector mirrors google::protobuf::compiler::MultiFileErrorCollector,
// receiving multiple errors and warnings during lexing, parsing, and semantic analysis.
type ErrorCollector interface {
	AddError(file string, line, col int, message string)
	AddWarning(file string, line, col int, message string)
}

// DiagnosticError aggregates one or more Diagnostic entries into an error value.
type DiagnosticError struct {
	Diagnostics []Diagnostic
}

func (e *DiagnosticError) Error() string {
	if len(e.Diagnostics) == 0 {
		return ""
	}
	parts := make([]string, len(e.Diagnostics))
	for i, d := range e.Diagnostics {
		parts[i] = d.String()
	}
	return strings.Join(parts, "\n")
}

// ListErrorCollector is an in-memory ErrorCollector preserving diagnostics in order.
type ListErrorCollector struct {
	Diagnostics []Diagnostic
}

// NewListErrorCollector creates an empty ListErrorCollector.
func NewListErrorCollector() *ListErrorCollector {
	return &ListErrorCollector{}
}

// AddError records an error diagnostic.
func (c *ListErrorCollector) AddError(file string, line, col int, message string) {
	c.Diagnostics = append(c.Diagnostics, Diagnostic{
		Severity: SeverityError,
		File:     file,
		Line:     line,
		Column:   col,
		Message:  message,
	})
}

// AddWarning records a warning diagnostic.
func (c *ListErrorCollector) AddWarning(file string, line, col int, message string) {
	c.Diagnostics = append(c.Diagnostics, Diagnostic{
		Severity: SeverityWarning,
		File:     file,
		Line:     line,
		Column:   col,
		Message:  message,
	})
}

// Errors returns only diagnostics with SeverityError.
func (c *ListErrorCollector) Errors() []Diagnostic {
	var out []Diagnostic
	for _, d := range c.Diagnostics {
		if d.Severity == SeverityError {
			out = append(out, d)
		}
	}
	return out
}

// Warnings returns only diagnostics with SeverityWarning.
func (c *ListErrorCollector) Warnings() []Diagnostic {
	var out []Diagnostic
	for _, d := range c.Diagnostics {
		if d.Severity == SeverityWarning {
			out = append(out, d)
		}
	}
	return out
}

// HasErrors reports whether any error diagnostic has been recorded.
func (c *ListErrorCollector) HasErrors() bool {
	for _, d := range c.Diagnostics {
		if d.Severity == SeverityError {
			return true
		}
	}
	return false
}

// HasWarnings reports whether any warning diagnostic has been recorded.
func (c *ListErrorCollector) HasWarnings() bool {
	for _, d := range c.Diagnostics {
		if d.Severity == SeverityWarning {
			return true
		}
	}
	return false
}

// Err returns a *DiagnosticError if any errors were recorded, or nil otherwise.
func (c *ListErrorCollector) Err() error {
	return c.ErrWithFatalWarnings(false)
}

// ErrWithFatalWarnings returns a *DiagnosticError if any errors were recorded,
// or if fatalWarnings is true and any warnings were recorded.
func (c *ListErrorCollector) ErrWithFatalWarnings(fatalWarnings bool) error {
	var failing []Diagnostic
	for _, d := range c.Diagnostics {
		if d.Severity == SeverityError || (fatalWarnings && d.Severity == SeverityWarning) {
			failing = append(failing, d)
		}
	}
	if len(failing) == 0 {
		return nil
	}
	return &DiagnosticError{Diagnostics: failing}
}

type localizedCollector struct {
	ErrorCollector
	lang i18n.Language
}

// WithLanguage localizes parser and semantic diagnostics for a single invocation.
func WithLanguage(c ErrorCollector, lang string) ErrorCollector {
	return &localizedCollector{c, i18n.Language(lang)}
}
func (c *localizedCollector) Language() i18n.Language { return c.lang }
