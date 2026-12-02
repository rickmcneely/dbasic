package analyzer

import (
	"strings"
	"testing"

	"github.com/zditech/dbasic/pkg/lexer"
	"github.com/zditech/dbasic/pkg/parser"
)

func analyzeClassic(src string) []string {
	p := parser.New(lexer.New(src))
	program := p.ParseProgram()
	p.WrapTopLevel(program)
	if errs := p.Errors(); len(errs) > 0 {
		return errs
	}
	a := New()
	a.SetSource(src)
	_, errs := a.Analyze(program)
	return errs
}

// What the classic features cannot do is reported when compiling, in terms
// of the BASIC that was written, rather than left for the Go build.
func TestClassicLimitsAreReported(t *testing.T) {
	for src, want := range map[string]string{
		"DIM n AS INTEGER\nDIM a(n TO 5) AS INTEGER\n":                                  "the lower bound of a must be known when compiling",
		"DIM a(1 TO 5) AS INTEGER\nREDIM a(0 TO 9)\n":                                   "REDIM cannot move the lower bound of a (it is 1)",
		"DIM a(5) AS INTEGER\nREDIM a(1 TO 9)\n":                                        "REDIM cannot move the lower bound of a",
		"DIM n AS INTEGER\nDIM s AS STRING * n\n":                                       "length of a fixed-length string",
		"TYPE T\n  n AS INTEGER\n  xs(k) AS INTEGER\nEND TYPE\nDIM k AS INTEGER\n":      "array inside a TYPE must be known when compiling",
		"DIM m AS MAP OF STRING TO INTEGER\nOPEN \"f\" FOR BINARY AS #1\nGET #1, , m\n": "GET cannot store a value of type",
		"MID$(\"literal\", 1, 1) = \"x\"\n":                                             "MID$(...) = needs a STRING variable",
		"DIM g(2, 2) AS INTEGER, n AS INTEGER\nPRINT UBOUND(g, n)\n":                    "says which subscript",
		"ON ERROR GOTO H\nIF TRUE THEN\nH:\nRESUME NEXT\nEND IF\n":                      "error handler's label is inside an IF or a loop",
		"RESUME Nowhere\n": "there is no label Nowhere",
	} {
		errs := analyzeClassic(src)
		if !strings.Contains(strings.Join(errs, "\n"), want) {
			t.Errorf("%q: errors do not mention %q:\n%s", src, want, strings.Join(errs, "\n"))
		}
	}
}

// The same features, used as they are meant to be, analyse cleanly.
func TestClassicFeaturesAnalyse(t *testing.T) {
	src := `CONST N = 4
TYPE Rec
    id AS INTEGER
    nm AS STRING * N
    marks(1 TO N) AS INTEGER
END TYPE
DIM r AS Rec, a(1 TO 10) AS INTEGER, g(-1 TO 1, 3) AS DOUBLE, s AS STRING * 6, t$, big&
DIM list() AS INTEGER
REDIM list(1 TO 5)
REDIM a(1 TO 20)
big& = 5& + UBOUND(g, 2) + LBOUND(a) + r.marks(2)
t$ = INPUT$(3) + INPUT$(1, #1) + MKI$(3) + COMMAND$
MID$(t$, 1, 2) = "ab"
LSET s = t$
PRINT 7.5 MOD 2; TRUE EQV FALSE IMP TRUE; ERR; ERL; CSRLIN; POS(0); LOF(1); LOC(1); SEEK(1)
OPEN "x" FOR RANDOM AS #1 LEN = 16
GET #1, 1, r
PUT #1, , r
FIELD #1, 8 AS t$
ON ERROR GOTO Handler
ERROR 5
END
Handler:
RESUME NEXT
`
	if errs := analyzeClassic(src); len(errs) > 0 {
		t.Fatalf("unexpected errors:\n%s", strings.Join(errs, "\n"))
	}
}
