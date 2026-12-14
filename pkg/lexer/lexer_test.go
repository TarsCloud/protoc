package lexer

import (
	"strings"
	"testing"
)

func TestLexerSpansAndComments(t *testing.T) {
	src := `// File header detached comment

// Leading comment line 1
// Leading comment line 2
module Demo {
    /**
     * Struct doc comment
     */
    struct User {
        /// User ID doc
        0 require int id; // inline trailing id
        1 optional string name = "hi"; /* block trailing */
    };
};
`
	l := NewLexer(src)
	tokens, err := l.Tokenize()
	if err != nil {
		t.Fatalf("Tokenize failed: %v", err)
	}

	if got := l.FileLeadingComments(); got != "File header detached comment" {
		t.Errorf("FileLeadingComments() = %q, want %q", got, "File header detached comment")
	}
	if len(l.Comments()) != 7 {
		t.Errorf("expected 7 comments captured, got %d", len(l.Comments()))
	}

	findTok := func(typ TokenType, val string) Token {
		t.Helper()
		for _, tok := range tokens {
			if tok.Type == typ && (val == "" || tok.Value == val) {
				return tok
			}
		}
		t.Fatalf("token %v(%q) not found", typ, val)
		return Token{}
	}

	modTok := findTok(TOKEN_MODULE, "module")
	if modTok.Line != 5 || modTok.Column != 1 || modTok.EndLine != 5 || modTok.EndColumn != 6 {
		t.Errorf("unexpected module span: %+v", modTok)
	}
	wantModComment := "Leading comment line 1\nLeading comment line 2"
	if modTok.LeadingComments != wantModComment {
		t.Errorf("module LeadingComments = %q, want %q", modTok.LeadingComments, wantModComment)
	}

	structTok := findTok(TOKEN_STRUCT, "struct")
	if structTok.LeadingComments != "Struct doc comment" {
		t.Errorf("struct LeadingComments = %q, want %q", structTok.LeadingComments, "Struct doc comment")
	}

	tag0Tok := findTok(TOKEN_INTEGER, "0")
	if tag0Tok.LeadingComments != "User ID doc" {
		t.Errorf("tag 0 LeadingComments = %q, want %q", tag0Tok.LeadingComments, "User ID doc")
	}

	// Trailing comments attach to the ';' tokens at the end of lines 11 and 12.
	foundInline := false
	foundBlock := false
	for _, tok := range tokens {
		if tok.Type == TOKEN_SEMICOLON {
			if tok.TrailingComments == "inline trailing id" {
				foundInline = true
			}
			if tok.TrailingComments == "block trailing" {
				foundBlock = true
			}
		}
	}
	if !foundInline {
		t.Errorf("expected inline trailing comment on ';' token")
	}
	if !foundBlock {
		t.Errorf("expected block trailing comment on ';' token")
	}
}

func TestLexerNumbersStringsAndKeywords(t *testing.T) {
	src := `#include "common.tars"
module M {
    const int A = -42;
    const int B = 0x1F;
    const long C = 100L;
    const float D = 3.5f;
    const double E = 1.2e-3d;
    const string S = "a\nb\t\"\\";
};`
	l := NewLexer(src)
	tokens, err := l.Tokenize()
	if err != nil {
		t.Fatalf("Tokenize failed: %v", err)
	}

	want := map[TokenType]string{
		TOKEN_INCLUDE:        "#include",
		TOKEN_INTEGER:        "-42",
		TOKEN_FLOAT_LITERAL:  "3.5",
		TOKEN_STRING_LITERAL: "common.tars",
	}
	for typ, val := range want {
		found := false
		for _, tok := range tokens {
			if tok.Type == typ && tok.Value == val {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing expected token type %v with value %q", typ, val)
		}
	}
}

func TestLexerErrors(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		wantErr string
	}{
		{
			name:    "unterminated string",
			src:     `const string s = "hello`,
			wantErr: "unterminated string literal",
		},
		{
			name:    "unterminated block comment",
			src:     "module M { /* never closed ",
			wantErr: "unterminated block comment",
		},
		{
			name:    "unexpected char",
			src:     "module M { @ }",
			wantErr: "unexpected character: @",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := NewLexer(tc.src)
			_, err := l.Tokenize()
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}
