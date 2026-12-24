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

// Package lexer provides lexical analysis for Tars IDL
package lexer

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/TarsCloud/protoc/internal/i18n"
)

// TokenType represents the type of a token
type TokenType int

const (
	TOKEN_EOF TokenType = iota
	TOKEN_ERROR

	// Keywords
	TOKEN_MODULE
	TOKEN_NAMESPACE
	TOKEN_STRUCT
	TOKEN_INTERFACE
	TOKEN_ENUM
	TOKEN_CONST
	TOKEN_VOID
	TOKEN_BOOL
	TOKEN_BYTE
	TOKEN_SHORT
	TOKEN_INT
	TOKEN_LONG
	TOKEN_FLOAT
	TOKEN_DOUBLE
	TOKEN_STRING
	TOKEN_VECTOR
	TOKEN_MAP
	TOKEN_REQUIRE
	TOKEN_OPTIONAL
	TOKEN_OUT
	TOKEN_ROUTEKEY
	TOKEN_KEY
	TOKEN_TRUE
	TOKEN_FALSE
	TOKEN_UNSIGNED
	TOKEN_INCLUDE

	// Literals
	TOKEN_IDENTIFIER
	TOKEN_INTEGER
	TOKEN_FLOAT_LITERAL
	TOKEN_STRING_LITERAL

	// Operators and punctuation
	TOKEN_LBRACE    // {
	TOKEN_RBRACE    // }
	TOKEN_LPAREN    // (
	TOKEN_RPAREN    // )
	TOKEN_LBRACKET  // [
	TOKEN_RBRACKET  // ]
	TOKEN_LANGLE    // <
	TOKEN_RANGLE    // >
	TOKEN_SEMICOLON // ;
	TOKEN_COMMA     // ,
	TOKEN_COLON     // :
	TOKEN_EQUALS    // =
	TOKEN_SCOPE     // ::
	TOKEN_ASTERISK  // *
)

var tokenNames = map[TokenType]string{
	TOKEN_EOF:            "EOF",
	TOKEN_ERROR:          "ERROR",
	TOKEN_MODULE:         "module",
	TOKEN_NAMESPACE:      "namespace",
	TOKEN_STRUCT:         "struct",
	TOKEN_INTERFACE:      "interface",
	TOKEN_ENUM:           "enum",
	TOKEN_CONST:          "const",
	TOKEN_VOID:           "void",
	TOKEN_BOOL:           "bool",
	TOKEN_BYTE:           "byte",
	TOKEN_SHORT:          "short",
	TOKEN_INT:            "int",
	TOKEN_LONG:           "long",
	TOKEN_FLOAT:          "float",
	TOKEN_DOUBLE:         "double",
	TOKEN_STRING:         "string",
	TOKEN_VECTOR:         "vector",
	TOKEN_MAP:            "map",
	TOKEN_REQUIRE:        "require",
	TOKEN_OPTIONAL:       "optional",
	TOKEN_OUT:            "out",
	TOKEN_ROUTEKEY:       "routekey",
	TOKEN_KEY:            "key",
	TOKEN_TRUE:           "true",
	TOKEN_FALSE:          "false",
	TOKEN_UNSIGNED:       "unsigned",
	TOKEN_INCLUDE:        "#include",
	TOKEN_IDENTIFIER:     "IDENTIFIER",
	TOKEN_INTEGER:        "INTEGER",
	TOKEN_FLOAT_LITERAL:  "FLOAT",
	TOKEN_STRING_LITERAL: "STRING",
	TOKEN_LBRACE:         "{",
	TOKEN_RBRACE:         "}",
	TOKEN_LPAREN:         "(",
	TOKEN_RPAREN:         ")",
	TOKEN_LBRACKET:       "[",
	TOKEN_RBRACKET:       "]",
	TOKEN_LANGLE:         "<",
	TOKEN_RANGLE:         ">",
	TOKEN_SEMICOLON:      ";",
	TOKEN_COMMA:          ",",
	TOKEN_COLON:          ":",
	TOKEN_EQUALS:         "=",
	TOKEN_SCOPE:          "::",
	TOKEN_ASTERISK:       "*",
}

var keywords = map[string]TokenType{
	"module":    TOKEN_MODULE,
	"namespace": TOKEN_NAMESPACE,
	"struct":    TOKEN_STRUCT,
	"interface": TOKEN_INTERFACE,
	"enum":      TOKEN_ENUM,
	"const":     TOKEN_CONST,
	"void":      TOKEN_VOID,
	"bool":      TOKEN_BOOL,
	"byte":      TOKEN_BYTE,
	"short":     TOKEN_SHORT,
	"int":       TOKEN_INT,
	"long":      TOKEN_LONG,
	"float":     TOKEN_FLOAT,
	"double":    TOKEN_DOUBLE,
	"string":    TOKEN_STRING,
	"vector":    TOKEN_VECTOR,
	"map":       TOKEN_MAP,
	"require":   TOKEN_REQUIRE,
	"optional":  TOKEN_OPTIONAL,
	"out":       TOKEN_OUT,
	"routekey":  TOKEN_ROUTEKEY,
	"key":       TOKEN_KEY,
	"true":      TOKEN_TRUE,
	"false":     TOKEN_FALSE,
	"unsigned":  TOKEN_UNSIGNED,
}

// Comment represents a lexical comment captured from Tars IDL source.
type Comment struct {
	Text      string
	Raw       string
	StartLine int
	StartCol  int
	EndLine   int
	EndCol    int
	IsBlock   bool
}

// Token represents a lexical token with source span and attached doc comments.
type Token struct {
	Type             TokenType
	Value            string
	Line             int
	Column           int
	EndLine          int
	EndColumn        int
	LeadingComments  string
	TrailingComments string
}

func (t Token) String() string {
	if name, ok := tokenNames[t.Type]; ok {
		if t.Value != "" && t.Type != TOKEN_EOF {
			return fmt.Sprintf("%s(%s) at %d:%d", name, t.Value, t.Line, t.Column)
		}
		return fmt.Sprintf("%s at %d:%d", name, t.Line, t.Column)
	}
	return fmt.Sprintf("UNKNOWN(%d) at %d:%d", t.Type, t.Line, t.Column)
}

// Lexer performs lexical analysis on Tars IDL source.
type Lexer struct {
	lang         i18n.Language
	input        string
	pos          int
	line         int
	column       int
	lastLine     int
	lastCol      int
	tokens       []Token
	comments     []Comment
	fileComments string
}

// SetLanguage selects the language of lexical errors for this lexer.
func (l *Lexer) SetLanguage(lang string) { l.lang = i18n.Language(lang) }

// NewLexer creates a new Lexer for the given input.
func NewLexer(input string) *Lexer {
	return &Lexer{
		input:    input,
		pos:      0,
		line:     1,
		column:   1,
		lastLine: 1,
		lastCol:  1,
	}
}

// Comments returns all comments captured during Tokenize.
func (l *Lexer) Comments() []Comment {
	out := make([]Comment, len(l.comments))
	copy(out, l.comments)
	return out
}

// FileLeadingComments returns detached leading comments at the very top of the file.
func (l *Lexer) FileLeadingComments() string {
	return l.fileComments
}

// Tokenize returns all tokens from the input with source spans and leading/trailing comments attached.
func (l *Lexer) Tokenize() ([]Token, error) {
	l.tokens = nil
	l.comments = nil
	l.fileComments = ""

	for {
		pendingComments, errTok := l.skipWhitespaceAndComments()
		if errTok != nil {
			l.tokens = append(l.tokens, *errTok)
			return nil, fmt.Errorf(l.lang.Text("lexer error at line %d, column %d: %s", "词法错误，第 %d 行第 %d 列: %s"), errTok.Line, errTok.Column, errTok.Value)
		}

		// Split pendingComments into trailing comments for the previous token
		// and leading comments for the upcoming token.
		leading := l.assignComments(pendingComments)

		token := l.nextTokenCore()
		token.LeadingComments = leading
		l.tokens = append(l.tokens, token)
		if token.Type == TOKEN_EOF {
			break
		}
		if token.Type == TOKEN_ERROR {
			return nil, fmt.Errorf(l.lang.Text("lexer error at line %d, column %d: %s", "词法错误，第 %d 行第 %d 列: %s"), token.Line, token.Column, token.Value)
		}
	}
	return l.tokens, nil
}

// assignComments attaches same-line trailing comments to the preceding token and
// returns contiguous leading comments for the upcoming token.
func (l *Lexer) assignComments(pending []Comment) string {
	if len(pending) == 0 {
		return ""
	}

	idx := 0
	// If there is a previous token and the first comment starts on the same line
	// where the previous token ended, attach it (and any same-line comments) as trailing.
	if len(l.tokens) > 0 {
		prev := &l.tokens[len(l.tokens)-1]
		var trailingParts []string
		for idx < len(pending) && pending[idx].StartLine == prev.EndLine {
			if pending[idx].Text != "" {
				trailingParts = append(trailingParts, pending[idx].Text)
			}
			idx++
		}
		if len(trailingParts) > 0 {
			joined := strings.Join(trailingParts, "\n")
			if prev.TrailingComments == "" {
				prev.TrailingComments = joined
			} else {
				prev.TrailingComments += "\n" + joined
			}
		}
	}

	rem := pending[idx:]
	if len(rem) == 0 {
		return ""
	}

	// Group remaining comments into contiguous blocks (separated by blank lines).
	// If the very first block at the top of the file is followed by a blank line
	// before any token, record it as file leading comments.
	var blocks [][]Comment
	cur := []Comment{rem[0]}
	for i := 1; i < len(rem); i++ {
		if rem[i].StartLine > rem[i-1].EndLine+1 {
			blocks = append(blocks, cur)
			cur = []Comment{rem[i]}
		} else {
			cur = append(cur, rem[i])
		}
	}
	blocks = append(blocks, cur)

	// Check whether the last comment block is separated from the next token by a blank line.
	lastBlock := blocks[len(blocks)-1]
	lastEndLine := lastBlock[len(lastBlock)-1].EndLine
	nextLine := l.line

	if len(l.tokens) == 0 && len(blocks) > 0 {
		if len(blocks) > 1 || nextLine > lastEndLine+1 {
			l.fileComments = joinCommentBlock(blocks[0])
		}
	}

	// Only attach the final block as LeadingComments if there is no blank line
	// between it and the upcoming token.
	if nextLine <= lastEndLine+1 {
		return joinCommentBlock(lastBlock)
	}
	return ""
}

func joinCommentBlock(block []Comment) string {
	var parts []string
	for _, c := range block {
		if c.Text != "" {
			parts = append(parts, c.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func (l *Lexer) nextTokenCore() Token {
	if l.pos >= len(l.input) {
		return Token{
			Type:      TOKEN_EOF,
			Line:      l.line,
			Column:    l.column,
			EndLine:   l.line,
			EndColumn: l.column,
		}
	}

	startLine := l.line
	startColumn := l.column
	ch := l.input[l.pos]

	// Check for #include
	if ch == '#' {
		if l.matchKeyword("#include") {
			l.advance(8)
			return l.makeToken(TOKEN_INCLUDE, "#include", startLine, startColumn)
		}
	}

	// Single character tokens
	switch ch {
	case '{':
		l.advance(1)
		return l.makeToken(TOKEN_LBRACE, "{", startLine, startColumn)
	case '}':
		l.advance(1)
		return l.makeToken(TOKEN_RBRACE, "}", startLine, startColumn)
	case '(':
		l.advance(1)
		return l.makeToken(TOKEN_LPAREN, "(", startLine, startColumn)
	case ')':
		l.advance(1)
		return l.makeToken(TOKEN_RPAREN, ")", startLine, startColumn)
	case '[':
		l.advance(1)
		return l.makeToken(TOKEN_LBRACKET, "[", startLine, startColumn)
	case ']':
		l.advance(1)
		return l.makeToken(TOKEN_RBRACKET, "]", startLine, startColumn)
	case '<':
		l.advance(1)
		return l.makeToken(TOKEN_LANGLE, "<", startLine, startColumn)
	case '>':
		l.advance(1)
		return l.makeToken(TOKEN_RANGLE, ">", startLine, startColumn)
	case ';':
		l.advance(1)
		return l.makeToken(TOKEN_SEMICOLON, ";", startLine, startColumn)
	case ',':
		l.advance(1)
		return l.makeToken(TOKEN_COMMA, ",", startLine, startColumn)
	case '=':
		l.advance(1)
		return l.makeToken(TOKEN_EQUALS, "=", startLine, startColumn)
	case '*':
		l.advance(1)
		return l.makeToken(TOKEN_ASTERISK, "*", startLine, startColumn)
	case ':':
		if l.pos+1 < len(l.input) && l.input[l.pos+1] == ':' {
			l.advance(2)
			return l.makeToken(TOKEN_SCOPE, "::", startLine, startColumn)
		}
		l.advance(1)
		return l.makeToken(TOKEN_COLON, ":", startLine, startColumn)
	case '"':
		return l.readString()
	}

	// Numbers
	if unicode.IsDigit(rune(ch)) || (ch == '-' && l.pos+1 < len(l.input) && unicode.IsDigit(rune(l.input[l.pos+1]))) {
		return l.readNumber()
	}

	// Identifiers and keywords
	if unicode.IsLetter(rune(ch)) || ch == '_' {
		return l.readIdentifier()
	}

	l.advance(1)
	return l.makeToken(TOKEN_ERROR, fmt.Sprintf(l.lang.Text("unexpected character: %c", "意外字符: %c"), ch), startLine, startColumn)
}

func (l *Lexer) makeToken(typ TokenType, val string, startLine, startCol int) Token {
	return Token{
		Type:      typ,
		Value:     val,
		Line:      startLine,
		Column:    startCol,
		EndLine:   l.lastLine,
		EndColumn: l.lastCol,
	}
}

func (l *Lexer) advance(n int) {
	for i := 0; i < n && l.pos < len(l.input); i++ {
		l.lastLine = l.line
		l.lastCol = l.column
		if l.input[l.pos] == '\n' {
			l.line++
			l.column = 1
		} else {
			l.column++
		}
		l.pos++
	}
}

func (l *Lexer) skipWhitespaceAndComments() ([]Comment, *Token) {
	var collected []Comment
	for l.pos < len(l.input) {
		ch := l.input[l.pos]

		// Skip whitespace
		if unicode.IsSpace(rune(ch)) {
			l.advance(1)
			continue
		}

		// Capture single-line comments
		if ch == '/' && l.pos+1 < len(l.input) && l.input[l.pos+1] == '/' {
			startLine := l.line
			startCol := l.column
			startPos := l.pos
			l.advance(2)
			for l.pos < len(l.input) && l.input[l.pos] != '\n' {
				l.advance(1)
			}
			raw := strings.TrimRight(l.input[startPos:l.pos], "\r")
			c := Comment{
				Text:      cleanLineComment(raw),
				Raw:       raw,
				StartLine: startLine,
				StartCol:  startCol,
				EndLine:   l.lastLine,
				EndCol:    l.lastCol,
				IsBlock:   false,
			}
			l.comments = append(l.comments, c)
			collected = append(collected, c)
			continue
		}

		// Capture multi-line comments
		if ch == '/' && l.pos+1 < len(l.input) && l.input[l.pos+1] == '*' {
			startLine := l.line
			startCol := l.column
			startPos := l.pos
			l.advance(2)
			closed := false
			for l.pos+1 < len(l.input) {
				if l.input[l.pos] == '*' && l.input[l.pos+1] == '/' {
					l.advance(2)
					closed = true
					break
				}
				l.advance(1)
			}
			if !closed {
				// Advance to end so we don't loop
				for l.pos < len(l.input) {
					l.advance(1)
				}
				tok := Token{
					Type:      TOKEN_ERROR,
					Value:     l.lang.Text("unterminated block comment", "块注释未闭合"),
					Line:      startLine,
					Column:    startCol,
					EndLine:   l.lastLine,
					EndColumn: l.lastCol,
				}
				return collected, &tok
			}
			raw := l.input[startPos:l.pos]
			c := Comment{
				Text:      cleanBlockComment(raw),
				Raw:       raw,
				StartLine: startLine,
				StartCol:  startCol,
				EndLine:   l.lastLine,
				EndCol:    l.lastCol,
				IsBlock:   true,
			}
			l.comments = append(l.comments, c)
			collected = append(collected, c)
			continue
		}

		break
	}
	return collected, nil
}

func cleanLineComment(raw string) string {
	s := strings.TrimPrefix(raw, "///")
	if len(s) == len(raw) {
		s = strings.TrimPrefix(raw, "//")
	}
	return strings.TrimSpace(s)
}

func cleanBlockComment(raw string) string {
	s := strings.TrimPrefix(raw, "/**")
	if len(s) == len(raw) {
		s = strings.TrimPrefix(raw, "/*")
	}
	s = strings.TrimSuffix(s, "*/")
	lines := strings.Split(s, "\n")
	var cleaned []string
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		line = strings.TrimPrefix(line, "*")
		line = strings.TrimSpace(line)
		cleaned = append(cleaned, line)
	}
	// Trim leading and trailing empty lines
	for len(cleaned) > 0 && cleaned[0] == "" {
		cleaned = cleaned[1:]
	}
	for len(cleaned) > 0 && cleaned[len(cleaned)-1] == "" {
		cleaned = cleaned[:len(cleaned)-1]
	}
	return strings.Join(cleaned, "\n")
}

func (l *Lexer) matchKeyword(keyword string) bool {
	if l.pos+len(keyword) > len(l.input) {
		return false
	}
	return l.input[l.pos:l.pos+len(keyword)] == keyword
}

func (l *Lexer) readString() Token {
	startLine := l.line
	startColumn := l.column
	l.advance(1) // Skip opening quote

	var sb strings.Builder
	for l.pos < len(l.input) {
		ch := l.input[l.pos]
		if ch == '"' {
			l.advance(1)
			return l.makeToken(TOKEN_STRING_LITERAL, sb.String(), startLine, startColumn)
		}
		if ch == '\\' && l.pos+1 < len(l.input) {
			l.advance(1)
			escaped := l.input[l.pos]
			switch escaped {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			case 'r':
				sb.WriteByte('\r')
			case '\\':
				sb.WriteByte('\\')
			case '"':
				sb.WriteByte('"')
			default:
				sb.WriteByte(escaped)
			}
			l.advance(1)
			continue
		}
		if ch == '\n' {
			return l.makeToken(TOKEN_ERROR, l.lang.Text("unterminated string literal", "字符串字面量未闭合"), startLine, startColumn)
		}
		sb.WriteByte(ch)
		l.advance(1)
	}
	return l.makeToken(TOKEN_ERROR, l.lang.Text("unterminated string literal", "字符串字面量未闭合"), startLine, startColumn)
}

func (l *Lexer) readNumber() Token {
	startLine := l.line
	startColumn := l.column
	startPos := l.pos

	// Handle negative sign
	if l.input[l.pos] == '-' {
		l.advance(1)
	}

	// Handle hex numbers
	if l.pos+1 < len(l.input) && l.input[l.pos] == '0' && (l.input[l.pos+1] == 'x' || l.input[l.pos+1] == 'X') {
		l.advance(2)
		for l.pos < len(l.input) && isHexDigit(l.input[l.pos]) {
			l.advance(1)
		}
		return l.makeToken(TOKEN_INTEGER, l.input[startPos:l.pos], startLine, startColumn)
	}

	// Read integer part
	for l.pos < len(l.input) && unicode.IsDigit(rune(l.input[l.pos])) {
		l.advance(1)
	}

	// Check for float
	isFloat := false
	if l.pos < len(l.input) && l.input[l.pos] == '.' {
		l.advance(1)
		isFloat = true
		for l.pos < len(l.input) && unicode.IsDigit(rune(l.input[l.pos])) {
			l.advance(1)
		}
	}

	// Check for exponent
	if l.pos < len(l.input) && (l.input[l.pos] == 'e' || l.input[l.pos] == 'E') {
		l.advance(1)
		isFloat = true
		if l.pos < len(l.input) && (l.input[l.pos] == '+' || l.input[l.pos] == '-') {
			l.advance(1)
		}
		for l.pos < len(l.input) && unicode.IsDigit(rune(l.input[l.pos])) {
			l.advance(1)
		}
	}

	value := l.input[startPos:l.pos]
	// Support optional numeric type suffixes used in TarsJava IDL files (e.g. 5.0f, 6.1d, 4L)
	if l.pos < len(l.input) {
		suffix := l.input[l.pos]
		if suffix == 'f' || suffix == 'F' || suffix == 'd' || suffix == 'D' {
			l.advance(1)
			isFloat = true
		} else if !isFloat && (suffix == 'l' || suffix == 'L') {
			l.advance(1)
		}
	}
	if isFloat {
		return l.makeToken(TOKEN_FLOAT_LITERAL, value, startLine, startColumn)
	}
	return l.makeToken(TOKEN_INTEGER, value, startLine, startColumn)
}

// IsIdentifier checks a complete name using the IDL lexer, including its keyword rules.
func IsIdentifier(name string) bool {
	tok := NewLexer(name).nextTokenCore()
	return tok.Type == TOKEN_IDENTIFIER && tok.Value == name
}

func (l *Lexer) readIdentifier() Token {
	startLine := l.line
	startColumn := l.column
	startPos := l.pos

	for l.pos < len(l.input) {
		ch := l.input[l.pos]
		if unicode.IsLetter(rune(ch)) || unicode.IsDigit(rune(ch)) || ch == '_' {
			l.advance(1)
		} else {
			break
		}
	}

	value := l.input[startPos:l.pos]
	if tokenType, ok := keywords[value]; ok {
		return l.makeToken(tokenType, value, startLine, startColumn)
	}
	return l.makeToken(TOKEN_IDENTIFIER, value, startLine, startColumn)
}

func isHexDigit(ch byte) bool {
	return unicode.IsDigit(rune(ch)) || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
}
