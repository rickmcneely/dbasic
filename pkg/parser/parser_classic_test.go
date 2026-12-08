package parser

import (
	"strings"
	"testing"

	"github.com/zditech/dbasic/pkg/lexer"
)

func parseClassic(t *testing.T, src string) (*Program, []string) {
	t.Helper()
	p := New(lexer.New(src))
	program := p.ParseProgram()
	p.WrapTopLevel(program)
	return program, p.Errors()
}

// The statement words added for classic programs are not reserved: each
// still works as a variable, a field, a label or the name of a SUB.
func TestClassicWordsStayUsableAsNames(t *testing.T) {
	src := `DIM width AS INTEGER, name AS STRING, field AS INTEGER, files AS INTEGER
DIM seek AS INTEGER, kill AS INTEGER, resume AS INTEGER, clear AS INTEGER, view AS INTEGER
DIM get AS INTEGER, put AS INTEGER, common AS INTEGER, shell AS STRING, environ AS STRING
DIM lset AS INTEGER, rset AS INTEGER, eqv AS INTEGER, imp AS INTEGER, lprint AS INTEGER
width = 80
width += 1
name = "x"
field = width + 1
files = field
seek = 1 : kill = 2 : resume = 3 : clear = 4 : view = 5 : get = 6 : put = 7 : common = 8
shell = "sh" : environ = "e" : lset = 1 : rset = 2 : eqv = 3 : imp = eqv + 1 : lprint = 9
GOTO Clear
Clear:
GOTO Resume
Resume:
PRINT width; name; field; files; seek; kill; resume; clear; view; get; put; common; shell; environ; lset; rset; eqv; imp; lprint
Write "to my own SUB"
Chain 3
SUB Write(s AS STRING)
    PRINT s
END SUB
SUB Chain(n AS INTEGER)
    PRINT n
END SUB
`
	_, errs := parseClassic(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected parse errors:\n%s", strings.Join(errs, "\n"))
	}
}

// Each of the classic statements parses into what it means.
func TestClassicStatementsParse(t *testing.T) {
	src := `DEFINT A-Z
COMMON SHARED total, label$
DIM a(1 TO 10), g(-2 TO 2, 5)
DIM s AS STRING * 8
ON ERROR GOTO Handler
ON ERROR RESUME NEXT
OPEN "f.dat" FOR RANDOM ACCESS READ WRITE SHARED AS #1 LEN = 20
OPEN "R", #2, "g.dat", 12
OPEN "h.dat" AS #3
FIELD #2, 8 AS label$, 4 AS s
GET #1, 5, total
PUT #1, , total
GET #2
SEEK #1, 3
LSET label$ = "x"
RSET label$ = "x"
MID$(label$, 2, 1) = "y"
NAME "a" AS "b"
FILES "*.txt"
FILES
WIDTH 80, 25
WIDTH LPRINT 132
VIEW PRINT 2 TO 20
VIEW PRINT
LPRINT "x"; total
WRITE "x", total
SLEEP
SHELL "dir"
ENVIRON "A=B"
CLEAR , , 2000
TRON
TROFF
ERROR 53
FOR i = 1 TO 2
FOR j = 1 TO 2
NEXT j, i
DEF FNdouble (x)
    FNdouble = x * 2
    EXIT DEF
END DEF
END
Handler:
RESUME NEXT
Again:
RESUME
Out:
RESUME Handler
SUB Quiet STATIC
    DIM calls AS INTEGER
END SUB
FUNCTION Answer%
    Answer% = 42
END FUNCTION
`
	program, errs := parseClassic(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected parse errors:\n%s", strings.Join(errs, "\n"))
	}

	counts := map[string]int{}
	var static bool
	Inspect(program, func(n Node) bool {
		switch s := n.(type) {
		case *OnErrStatement:
			if s.Classic {
				counts["on error"]++
			}
		case *ResumeStatement:
			counts["resume"]++
		case *RecordIOStatement:
			counts["record"]++
		case *FieldStatement:
			counts["field"]++
		case *OpenStatement:
			counts["open "+s.Mode]++
		case *DimStatement:
			if len(s.Lowers) > 0 {
				counts["bounds"]++
			}
			if s.Type != nil && s.Type.FixedLen != nil {
				counts["fixed"]++
			}
			static = static || s.IsStatic
		case *PrintStatement:
			if s.Printer {
				counts["lprint"]++
			}
			if s.IsWrite {
				counts["write"]++
			}
		case *ForStatement:
			counts["for"]++
		}
		return true
	})
	want := map[string]int{"on error": 2, "resume": 3, "record": 3, "field": 1, "open RANDOM": 2, "open ": 1,
		"bounds": 2, "fixed": 1, "lprint": 1, "write": 1, "for": 2}
	for k, v := range want {
		if counts[k] != v {
			t.Errorf("%s: found %d, want %d (all: %v)", k, counts[k], v, counts)
		}
	}
	if !static {
		t.Error("SUB ... STATIC did not make its DIM static")
	}
}

// What is not supported says so, and says what to use.
func TestClassicRefusalsExplainThemselves(t *testing.T) {
	for src, want := range map[string]string{
		"ON PEN GOSUB Tick\nTick:\nRETURN\n":    "event trapping",
		"ON COM(1) GOSUB Tick\nTick:\nRETURN\n": "event trapping",
		"ON TIMER GOSUB Tick\nTick:\nRETURN\n":  "expected (",
		"RUN\n":                                 "RUN with no program name",
		"FOR i = 1 TO 2\nNEXT i, j\n":           "NEXT names more loops than are open",
		"DIM s AS STRING * \n":                  "length of the string",
		"DEF FNa (x)\n  FNa = x\n":              "END DEF",
	} {
		_, errs := parseClassic(t, src)
		if !strings.Contains(strings.Join(errs, "\n"), want) {
			t.Errorf("%q: errors do not mention %q:\n%s", src, want, strings.Join(errs, "\n"))
		}
	}
}

// Event traps: the clock and the keyboard.
func TestEventTrapsParse(t *testing.T) {
	prog, errs := parseClassic(t, "ON TIMER(2) GOSUB Tick\nON KEY(11) GOSUB Up\nTIMER ON : TIMER STOP : TIMER OFF\n"+
		"KEY(11) ON\nKEY(n + 1) STOP\nKEY(1) OFF\nKEY OFF\nkey(3) = 4\ntimer = 5\nTick:\nUp:\nRETURN\n")
	if len(errs) > 0 {
		t.Fatalf("unexpected errors:\n%s", strings.Join(errs, "\n"))
	}
	var got []string
	Inspect(prog, func(n Node) bool {
		switch s := n.(type) {
		case *OnGotoStatement:
			got = append(got, s.String())
		case *EventSwitchStatement:
			got = append(got, s.String())
		}
		return true
	})
	want := "ON TIMER(2) GOSUB Tick|ON KEY(11) GOSUB Up|TIMER ON|TIMER STOP|TIMER OFF|KEY(11) ON|KEY((n + 1)) STOP|KEY(1) OFF"
	if strings.Join(got, "|") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, "|"), want)
	}
}
