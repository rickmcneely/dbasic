package analyzer

import (
	"strings"
	"testing"
)

// Undeclared variables are an error unless the program says OPTION IMPLICIT.
func TestImplicitIsOptIn(t *testing.T) {
	for src, want := range map[string]string{
		"x = 5\n":                  "undefined: x",
		"PRINT a(3)\n":             "undefined function: a",
		"INPUT n\n":                "undefined variable: n",
		"OPTION EXPLICIT\nx = 5\n": "undefined: x",
		"OPTION EXPLICIT\nOPTION IMPLICIT\nx=5\n":  "OPTION EXPLICIT and OPTION IMPLICIT cannot both be given",
		"OPTION IMPLICIT\nOPTION EXPLICIT\nx=5\n":  "OPTION EXPLICIT and OPTION IMPLICIT cannot both be given",
		"OPTION IMPLICIT\na$ = 5\n":                "cannot assign INTEGER to STRING",
		"OPTION IMPLICIT\nDEFSTR S\ns = 5\n":       "cannot assign INTEGER to STRING",
		"OPTION IMPLICIT\nx = Missing()\n":         "undefined function: Missing",
		"OPTION IMPLICIT\na(1) = 2\na(1, 2) = 3\n": "too many subscripts",
	} {
		errs := analyzeClassic(src)
		if !strings.Contains(strings.Join(errs, "\n"), want) {
			t.Errorf("%q: errors do not mention %q:\n%s", src, want, strings.Join(errs, "\n"))
		}
	}
}

func TestImplicitVariablesAnalyse(t *testing.T) {
	src := `OPTION IMPLICIT
DEFINT I-N
10 a$ = "x" : n = 3 : x = 1.5 : c% = 2 : big& = 5 : s! = 1 : d# = 2
20 FOR i = 1 TO n : t(i) = x * i : g(i, 1) = 2 : NEXT i
30 INPUT who$, age : READ r, r$ : DATA 1, "one"
40 LET q = 7 : LINE INPUT l$ : SWAP x, y
50 Show
SUB Show
    SHARED total
    total = total + local
END SUB
FUNCTION Twice(v AS DOUBLE) AS DOUBLE
    Twice = v * 2 + extra
END FUNCTION
`
	if errs := analyzeClassic(src); len(errs) > 0 {
		t.Fatalf("unexpected errors:\n%s", strings.Join(errs, "\n"))
	}
}

func TestEventsEmbedAndCgoAreChecked(t *testing.T) {
	for src, want := range map[string]string{
		"ON TIMER(0) GOSUB T\nT:\nRETURN\n":                 "ON TIMER(n) counts seconds",
		"ON TIMER(\"x\") GOSUB T\nT:\nRETURN\n":             "ON TIMER(n) needs a number",
		"ON TIMER(1) GOSUB Nowhere\n":                       "Nowhere",
		"ON KEY(15) GOSUB T\nT:\nRETURN\n":                  "KEY(15) is not a key that can be trapped",
		"KEY(99) ON\n":                                      "KEY(99) is not a key that can be trapped",
		"SUB Main()\nEMBEDDED x$ FROM \"a.txt\"\nEND SUB\n": "EMBEDDED belongs at the top of the program",
		"EMBEDDED x AS INTEGER FROM \"a.txt\"\n":            "is a STRING, BYTES or an embed.FS",
		"EMBEDDED x$ FROM \"a.txt\", \"b.txt\"\n":           "holds exactly one embedded file",
		"EMBEDDED x AS embed.FS FROM \"a\"\n":               "embed.FS needs IMPORT",
		"EMBEDDED x$ FROM \"../a.txt\"\n":                   "is not a file the program can embed",
		"SUB Main()\nCGO\nint x;\nEND CGO\nEND SUB\n":       "a CGO block belongs at the top of the program",
	} {
		errs := analyzeClassic(src)
		if !strings.Contains(strings.Join(errs, "\n"), want) {
			t.Errorf("%q: errors do not mention %q:\n%s", src, want, strings.Join(errs, "\n"))
		}
	}
	src := `IMPORT "embed"
IMPORT "C"
CGO
static int one(void) { return 1; }
END CGO
EMBEDDED a$ FROM "a.txt"
EMBEDDED b AS BYTES FROM "b.bin"
EMBEDDED c AS []BYTE FROM "b.bin"
EMBEDDED d AS embed.FS FROM "static", "all:tmpl/*.html"
DIM k$, n AS INTEGER
ON TIMER(2) GOSUB Tick
ON KEY(n + 1) GOSUB Tick
TIMER ON : KEY(1) ON : KEY(n) STOP : TIMER OFF
k$ = INKEY$ + a$
PRINT LEN(b) + LEN(c); C.one()
END
Tick:
RETURN
`
	if errs := analyzeClassic(src); len(errs) > 0 {
		t.Fatalf("unexpected errors:\n%s", strings.Join(errs, "\n"))
	}
}
