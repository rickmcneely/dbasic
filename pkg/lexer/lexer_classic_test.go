package lexer

import "testing"

// A number may carry a classic type suffix, and a DOUBLE may be written
// with a D exponent. The token keeps the text as it was written (so the
// formatter gives it back unchanged); NumberText is the form to parse.
func TestClassicNumberForms(t *testing.T) {
	cases := []struct {
		src  string
		typ  TokenType
		lit  string
		text string
	}{
		{"1D+2", TOKEN_FLOAT, "1D+2", "1e+2"},
		{"2.5d-1", TOKEN_FLOAT, "2.5d-1", "2.5e-1"},
		{"1d3", TOKEN_FLOAT, "1d3", "1e3"},
		{"10%", TOKEN_INT, "10%", "10"},
		{"100000&", TOKEN_INT, "100000&", "100000"},
		{"2.5!", TOKEN_FLOAT, "2.5!", "2.5"},
		{"3#", TOKEN_FLOAT, "3#", "3"},
		{"7!", TOKEN_FLOAT, "7!", "7"},
		{"0x1D", TOKEN_INT, "0x1D", "0x1D"},
	}
	for _, tc := range cases {
		tok := New(tc.src).NextToken()
		if tok.Type != tc.typ || tok.Literal != tc.lit {
			t.Errorf("%q: got %s %q, want %s %q", tc.src, tok.Type, tok.Literal, tc.typ, tc.lit)
		}
		if got := NumberText(tok.Literal); got != tc.text {
			t.Errorf("NumberText(%q) = %q, want %q", tok.Literal, got, tc.text)
		}
	}
}

// & is the LONG suffix and also the operator that joins strings. It is the
// suffix only where nothing that could be joined on follows it.
func TestAmpersandSuffixOrJoin(t *testing.T) {
	cases := []struct {
		src  string
		want []string
	}{
		{"count& = 5", []string{"count&", "=", "5"}},
		{"DIM a&, b&", []string{"DIM", "a&", ",", "b&"}},
		{"x = count& + 1", []string{"x", "=", "count&", "+", "1"}},
		{"f(count&)", []string{"f", "(", "count&", ")"}},
		{"FOR i& = 1& TO 9&", []string{"FOR", "i&", "=", "1&", "TO", "9&"}},
		{"a&b", []string{"a", "&", "b"}},
		{"a & b", []string{"a", "&", "b"}},
		{"n&\"x\"", []string{"n", "&", "x"}},
		{"5&\"x\"", []string{"5", "&", "x"}},
		{"s &= t", []string{"s", "&=", "t"}},
		{"s&= t", []string{"s", "&=", "t"}},
		{"x = a &HFF", []string{"x", "=", "a", "0xFF"}},
		// Once a name has been seen as a LONG it is one wherever it is met.
		{"DIM c&\nc&=5\nc& - 1", []string{"DIM", "c&", "\n", "c&", "=", "5", "\n", "c&", "-", "1"}},
		// A FUNCTION named with & is known before the line that defines it.
		{"PRINT Twice&(4)\nFUNCTION Twice&(n&)", []string{"PRINT", "Twice&", "(", "4", ")", "\n",
			"FUNCTION", "Twice&", "(", "n&", ")"}},
	}
	for _, tc := range cases {
		l := New(tc.src)
		var got []string
		for {
			tok := l.NextToken()
			if tok.Type == TOKEN_EOF {
				break
			}
			got = append(got, tok.Literal)
		}
		if len(got) != len(tc.want) {
			t.Errorf("%q: got %q, want %q", tc.src, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%q: got %q, want %q", tc.src, got, tc.want)
				break
			}
		}
	}
}

// CGO ... END CGO is taken whole, as one token; the word is otherwise an
// ordinary name.
func TestCgoBlock(t *testing.T) {
	src := "x = 1\n  CGO  \n#include <a.h>\nchar c = 'x'; // \"q\"\n\n end  cgo\nPRINT cgo\ncgo = 2\n"
	var kinds []TokenType
	var block Token
	l := New(src)
	for tok := l.NextToken(); tok.Type != TOKEN_EOF; tok = l.NextToken() {
		kinds = append(kinds, tok.Type)
		if tok.Type == TOKEN_CGO_BLOCK {
			block = tok
		}
	}
	if want := "#include <a.h>\nchar c = 'x'; // \"q\"\n"; block.Literal != want {
		t.Errorf("block text = %q, want %q", block.Literal, want)
	}
	if block.Line != 2 {
		t.Errorf("block starts on line %d, want 2", block.Line)
	}
	want := []TokenType{TOKEN_IDENT, TOKEN_ASSIGN, TOKEN_INT, TOKEN_NEWLINE, TOKEN_CGO_BLOCK, TOKEN_NEWLINE,
		TOKEN_PRINT, TOKEN_IDENT, TOKEN_NEWLINE, TOKEN_IDENT, TOKEN_ASSIGN, TOKEN_INT, TOKEN_NEWLINE}
	if len(kinds) != len(want) {
		t.Fatalf("got %d tokens, want %d: %v", len(kinds), len(want), kinds)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Errorf("token %d is %v, want %v", i, kinds[i], want[i])
		}
	}

	// The PRINT after the block is on the line it is written on.
	l = New(src)
	for tok := l.NextToken(); tok.Type != TOKEN_EOF; tok = l.NextToken() {
		if tok.Type == TOKEN_PRINT && tok.Line != 7 {
			t.Errorf("PRINT after the block is reported on line %d, want 7", tok.Line)
		}
	}

	// With no END CGO, or with something else on the line, it is a name.
	for _, plain := range []string{"cgo\nPRINT 1\n", "cgo = 1\nEND CGO\n", "x = cgo\nEND CGO\n", "CGO\n"} {
		l := New(plain)
		for tok := l.NextToken(); tok.Type != TOKEN_EOF; tok = l.NextToken() {
			if tok.Type == TOKEN_CGO_BLOCK {
				t.Errorf("%q was read as a CGO block", plain)
			}
		}
	}
}
