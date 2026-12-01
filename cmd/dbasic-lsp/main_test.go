package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zditech/dbasic/pkg/lexer"
	"github.com/zditech/dbasic/pkg/parser"
)

// A clean file must publish an empty list of diagnostics. JSON null is not
// a list, and an editor is entitled to reject it.
func TestCleanFileHasEmptyNotNullDiagnostics(t *testing.T) {
	diags := analyze("SUB Main()\n    PRINT \"hi\"\nEND SUB\n")
	out, err := json.Marshal(diags)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "[]" {
		t.Errorf("diagnostics for a clean file = %s, want []", out)
	}
}

// A classic program -- statements at the top level, no SUB Main -- is a
// correct program and must not be flagged.
func TestClassicProgramIsClean(t *testing.T) {
	src := "DIM total AS INTEGER\nFOR i = 1 TO 3 : total = total + i : NEXT\nGOSUB Show\nEND\nShow:\n    PRINT total\n    RETURN\n"
	if diags := analyze(src); len(diags) != 0 {
		t.Errorf("unexpected diagnostics: %+v", diags)
	}
}

// The server sees files as they are being typed. Whatever state they are
// in, it must answer with diagnostics -- from the parser and, for the parts
// that did parse, from the analyzer -- and never crash.
func TestHalfTypedFilesGetDiagnostics(t *testing.T) {
	whole := "TYPE Point\n    X AS INTEGER\nEND TYPE\nSUB Main()\n    DIM p AS Point\n    FOR i = 1 TO 10\n        PRINT p.X + undefinedThing\n    NEXT\n    SELECT CASE p.X\n        CASE 1 TO 5\n            PRINT \"low\"\n    END SELECT\nEND SUB\n"
	for cut := 0; cut <= len(whole); cut++ {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("crashed on a file cut at byte %d: %v\n%s", cut, r, whole[:cut])
				}
			}()
			analyze(whole[:cut])
		}()
	}
	diags := analyze(whole)
	found := false
	for _, d := range diags {
		if strings.Contains(d.Message, "undefinedThing") {
			found = true
		}
	}
	if !found {
		t.Errorf("the undefined name was not reported: %+v", diags)
	}
}

// Outline entries and go-to-definition targets must sit exactly on the name.
func TestSymbolRangesCoverTheName(t *testing.T) {
	src := "DIM counter AS INTEGER\n\nSUB   ShowIt(n AS INTEGER)\nEND SUB\n\nINTERFACE Shape\n    FUNCTION Area() AS DOUBLE\nEND INTERFACE\n\nENUM Color\n    Red\n    Green\nEND ENUM\n"
	lines := strings.Split(src, "\n")
	prog := parser.New(lexer.New(src)).ParseProgram()
	idx := indexProgram(prog)

	var check func(d defInfo)
	check = func(d defInfo) {
		r := identRange(d)
		line := lines[r.Start.Line]
		if r.End.Character > len(line) || line[r.Start.Character:r.End.Character] != d.name {
			t.Errorf("%s: range %d:%d-%d does not cover the name in %q", d.name, r.Start.Line, r.Start.Character, r.End.Character, line)
		}
		for _, f := range d.fields {
			check(f)
		}
	}
	names := map[string]bool{}
	for _, d := range idx.tree {
		names[d.name] = true
		check(d)
	}
	for _, want := range []string{"counter", "ShowIt", "Shape", "Color"} {
		if !names[want] {
			t.Errorf("%s is missing from the outline", want)
		}
	}
	if _, ok := idx.flat["GREEN"]; !ok {
		t.Error("ENUM members should be findable by name")
	}
}
