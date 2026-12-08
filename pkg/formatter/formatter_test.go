package formatter

import (
	"strings"
	"testing"
)

func TestFormatBasicSpacing(t *testing.T) {
	in := `SUB Main()
DIM x AS INTEGER=5
PRINT  "hello"
END SUB`
	want := `SUB Main()
    DIM x AS INTEGER = 5
    PRINT "hello"
END SUB
`
	got, err := Format(in)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFormatIfElseIndent(t *testing.T) {
	in := `SUB Main()
IF x = 1 THEN
PRINT "one"
ELSEIF x = 2 THEN
PRINT "two"
ELSE
PRINT "other"
ENDIF
END SUB`
	got, _ := Format(in)
	expected := []string{
		"SUB Main()",
		"    IF x = 1 THEN",
		"        PRINT \"one\"",
		"    ELSEIF x = 2 THEN",
		"        PRINT \"two\"",
		"    ELSE",
		"        PRINT \"other\"",
		"    ENDIF",
		"END SUB",
	}
	for _, line := range expected {
		if !strings.Contains(got, line+"\n") {
			t.Errorf("missing line %q in:\n%s", line, got)
		}
	}
}

func TestFormatSelectCase(t *testing.T) {
	in := `SUB Main()
SELECT CASE x
CASE 1
PRINT "one"
CASE 2
PRINT "two"
END SELECT
END SUB`
	got, _ := Format(in)
	expected := []string{
		"    SELECT CASE x",
		"        CASE 1",
		"            PRINT \"one\"",
		"        CASE 2",
		"            PRINT \"two\"",
		"    END SELECT",
	}
	for _, line := range expected {
		if !strings.Contains(got, line+"\n") {
			t.Errorf("missing line %q in:\n%s", line, got)
		}
	}
}

func TestFormatPreservesComments(t *testing.T) {
	in := `' header
SUB Main()
    ' inline note
    PRINT "hi" ' trailing
END SUB`
	got, _ := Format(in)
	if !strings.Contains(got, "' header") {
		t.Error("lost top-level comment")
	}
	if !strings.Contains(got, "    ' inline note") {
		t.Error("inline comment lost or not indented")
	}
	if !strings.Contains(got, `PRINT "hi"  ' trailing`) {
		t.Errorf("trailing comment lost or wrong spacing:\n%s", got)
	}
}

func TestFormatIdempotent(t *testing.T) {
	in := `SUB Main()
    DIM xs(3) AS INTEGER
    FOR i = 1 TO 10
        IF i MOD 2 = 0 THEN
            PRINT i
        ENDIF
    NEXT i
END SUB
`
	once, _ := Format(in)
	twice, _ := Format(once)
	if once != twice {
		t.Errorf("not idempotent:\nonce:\n%s\ntwice:\n%s", once, twice)
	}
}

// TestFormatKeywordMethodNames covers the regression where reserved
// words used as method names after `.` (e.g. .Error(), .String(),
// .Bytes(), .Type()) were uppercased AND had a stray space inserted
// before the call paren — both of which broke the resulting Go.
func TestFormatKeywordMethodNames(t *testing.T) {
	in := `SUB Demo(e AS ERROR)
PRINT e.Error()
PRINT e.String()
DIM b AS BYTES
PRINT b.Bytes()
END SUB
`
	got, err := Format(in)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	for _, want := range []string{
		"e.Error()",
		"e.String()",
		"b.Bytes()",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in formatted output, got:\n%s", want, got)
		}
	}
	// Negative checks: must not have uppercased the method name nor
	// inserted a space before the paren.
	for _, bad := range []string{"e.ERROR", "e.STRING", "b.BYTES", "Error ()", "String ()", "Bytes ()"} {
		if strings.Contains(got, bad) {
			t.Errorf("unexpected %q in formatted output:\n%s", bad, got)
		}
	}
}

// TestFormatLabelAtColumnZero covers the regression where GOTO target
// labels (e.g. `Bad:`) were indented along with surrounding code
// instead of emitting flush-left.
func TestFormatLabelAtColumnZero(t *testing.T) {
	in := `SUB Demo()
ONERR GOTO Bad
PRINT "ok"
RETURN
Bad:
PRINT "fail"
END SUB
`
	got, err := Format(in)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if !strings.Contains(got, "\nBad:\n") {
		t.Errorf("label `Bad:` not flush-left, got:\n%s", got)
	}
	// Make sure surrounding lines stayed indented.
	if !strings.Contains(got, "    ONERR GOTO Bad") {
		t.Errorf("surrounding ONERR line not indented, got:\n%s", got)
	}
	if !strings.Contains(got, "    RETURN") {
		t.Errorf("surrounding RETURN not indented, got:\n%s", got)
	}
}

// goNotation is every piece of Go-facing notation added after 0.3.0, written
// the way the formatter should leave it.
const goNotation = `IMPORT . "path"
IMPORT _ "embed"

TYPE Float = DOUBLE
TYPE Handler = FUNCTION(STRING) AS ERROR
TYPE Car
    EMBED POINTER TO Engine
    bytes AS INTEGER
END TYPE

INTERFACE Number
    ~INTEGER OR ~DOUBLE
    FUNCTION Next() AS BOOLEAN
END INTERFACE

FUNCTION (r AS POINTER TO Rows) Next() AS BOOLEAN
    RETURN TRUE
END FUNCTION

SUB (r AS POINTER TO Rows) Print(s AS STRING)
END SUB

FUNCTION Countdown(top AS INTEGER) AS FUNCTION(FUNCTION(INTEGER) AS BOOLEAN)
    RETURN SUB(yield AS FUNCTION(INTEGER) AS BOOLEAN)
        yield(top)
    END SUB
END FUNCTION

FUNCTION Longer(OF T AS ~STRING OR ~[]BYTE)(a AS T, b AS T) AS T
    RETURN a
END FUNCTION

SUB Main()
    DIM a AS [3]INTEGER = [3]INTEGER{1, 2, 3}
    DIM b = [...]STRING{"x", "y"}
    DIM m = MAP OF STRING TO INTEGER{"a": 1, "b": 2}
    DIM big = MAP OF STRING TO []INTEGER{
        "one": []INTEGER{1},
        "two": []INTEGER{1, 2},
    }
    DIM p = Pair OF (STRING, INTEGER){Key: "k", Value: 9}
    DIM q = @Tree OF STRING{Val: "l"}
    DIM pt AS TYPE{X AS INTEGER, Y AS INTEGER}
    DIM o = TYPE{X AS INTEGER, Y AS INTEGER}{1, 2}
    DIM fm = template.FuncMap{"up": strings.ToUpper}
    DIM bits = (POINTER TO UINT32)(unsafe.Pointer(@f))
    DIM f = Acc.Add
    DIM z AS COMPLEX128 = Complex(3, 4)
    DIM r AS RUNE = RUNE("a")
    PRINT 1_000_000; 0xFF_FF; 0x1p4; Base("/a/b")
    PRINT 1 /* in the middle */ + 2
    /* a comment
       over two lines */
    x = +5
    y = - -x
    x MOD= 3
    x %= 3
    x <<= 4
    x >>= 1
    x++
    x--
    IF x > 0 THEN x++ ELSE x--
    FOR EACH v IN []INTEGER{1, 2}
        PRINT v
    NEXT
outer:
    FOR i = 1 TO 3
        FOR j = 1 TO 3
            IF j = 2 THEN CONTINUE outer
            IF i = 3 THEN EXIT FOR outer
        NEXT
    NEXT
    SELECT CASE x
        CASE 1
            PRINT "one"
            FALLTHROUGH
        CASE 2
            PRINT "two"
    END SELECT
    CLEAR(m)
    Println("done")
END SUB
`

// The formatter must hand the newer notation back exactly as it should be
// written, and formatting that again must change nothing.
func TestFormatGoNotation(t *testing.T) {
	got, err := Format(goNotation)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if got != goNotation {
		gl, wl := strings.Split(got, "\n"), strings.Split(goNotation, "\n")
		for i := 0; i < len(gl) && i < len(wl); i++ {
			if gl[i] != wl[i] {
				t.Errorf("line %d:\n got: %q\nwant: %q", i+1, gl[i], wl[i])
			}
		}
		if len(gl) != len(wl) {
			t.Errorf("got %d lines, want %d", len(gl), len(wl))
		}
	}
	again, _ := Format(got)
	if again != got {
		t.Errorf("not idempotent:\nonce:\n%s\ntwice:\n%s", got, again)
	}
}

// Sloppy spacing and lower-case keywords come out in the standard form.
func TestFormatGoNotationNormalises(t *testing.T) {
	for in, want := range map[string]string{
		"x ++":              "x++",
		"x  mod=  3":        "x MOD= 3",
		"x<<=1":             "x <<= 1",
		"type Float=double": "TYPE Float = DOUBLE",
		"dim m = map of string to integer {\"a\":1}": "DIM m = MAP OF STRING TO INTEGER{\"a\": 1}",
		"exit for outer":              "EXIT FOR outer",
		"continue outer":              "CONTINUE outer",
		"import . \"path\"":           "IMPORT . \"path\"",
		"y = xs [ 1 : 3 : 4 ]":        "y = xs[1: 3: 4]",
		"embed pointer to Engine":     "EMBED POINTER TO Engine",
		"dim p as type{X as integer}": "DIM p AS TYPE{X AS INTEGER}",
		"n = +  5":                    "n = +5",
	} {
		got, _ := Format(in + "\n")
		if strings.TrimRight(got, "\n") != want {
			t.Errorf("Format(%q) = %q, want %q", in, strings.TrimRight(got, "\n"), want)
		}
	}
}

// The classic statements added for QBasic programs come through the
// formatter meaning what they meant, and formatting them twice changes
// nothing more.
const classicForms = `'$INCLUDE: 'decls.bi'
DEFINT A-Z
DEFSTR S, T-V
COMMON SHARED total AS INTEGER, label$
DIM a(1 TO 10) AS INTEGER, g(-2 TO 2, 5) AS DOUBLE, s AS STRING * 8
DIM big&, d AS DOUBLE
big& = 100000& * 2
d = 1D+2 + 2.5! + 3# + 10%
ON ERROR GOTO Handler
OPEN "f.dat" FOR RANDOM AS #1 LEN = 20
OPEN "R", #2, "g.dat", 12
FIELD #2, 8 AS label$, 4 AS s
GET #1, 5, total
PUT #1,, total
SEEK #1, 3
LSET label$ = "x"
MID$(label$, 2, 1) = "y"
NAME "a" AS "b"
VIEW PRINT 2 TO 20
LPRINT "x"; total
WRITE "x", total
PRINT a EQV b IMP c; 7.5 MOD 2; UBOUND(g, 2); INPUT$(1, #1)
FOR i = 1 TO 2
    FOR j = 1 TO 2
        total = total + 1
NEXT j, i
DEF FNdouble(x)
    FNdouble = x * 2
    EXIT DEF
END DEF
END
Handler:
RESUME NEXT

SUB Quiet STATIC
    DIM calls AS INTEGER
END SUB

TYPE Rec
    nm AS STRING * 4
    marks(1 TO 3) AS INTEGER
END TYPE
`

func TestFormatClassicFormsSurvive(t *testing.T) {
	got, err := Format(classicForms)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if got != classicForms {
		gl, wl := strings.Split(got, "\n"), strings.Split(classicForms, "\n")
		for i := 0; i < len(gl) && i < len(wl); i++ {
			if gl[i] != wl[i] {
				t.Errorf("line %d:\n got: %q\nwant: %q", i+1, gl[i], wl[i])
			}
		}
		if len(gl) != len(wl) {
			t.Errorf("got %d lines, want %d", len(gl), len(wl))
		}
	}
	again, _ := Format(got)
	if again != got {
		t.Errorf("not idempotent:\nonce:\n%s\ntwice:\n%s", got, again)
	}
}

func TestFormatClassicFormsNormalise(t *testing.T) {
	for in, want := range map[string]string{
		"defint a - z":                "defint a-z",
		"dim a ( 1 to 10 ) as long":   "DIM a(1 TO 10) AS LONG",
		"dim s as string*8":           "DIM s AS STRING * 8",
		"ON error RESUME next":        "ON ERROR RESUME NEXT",
		"GET #1 , 5 , rec":            "GET #1, 5, rec",
		"REM $DYNAMIC":                "'$DYNAMIC",
		"x&=1":                        "x &= 1",
		"c& = c&+1":                   "c& = c& + 1",
		"open \"I\" , #1 , \"f.txt\"": "open \"I\", #1, \"f.txt\"",
	} {
		got, _ := Format(in + "\n")
		if strings.TrimRight(got, "\n") != want {
			t.Errorf("Format(%q) = %q, want %q", in, strings.TrimRight(got, "\n"), want)
		}
	}
}

// OPTION IMPLICIT, INKEY$, the event traps, EMBEDDED and a CGO block all
// come through the formatter as they were written, and a second pass
// changes nothing. The C inside a CGO block is not BASIC and is not touched.
const lastRowForms = `OPTION IMPLICIT
IMPORT "C"
IMPORT "embed"

CGO
#include <stdio.h>
/* it's C: an apostrophe, a "quote", if for while */
static int   twice(int n){return 2*n;}   // spacing kept

  #define DEEP 1
END CGO

EMBEDDED banner$ FROM "banner.txt"
EMBEDDED logo AS BYTES FROM "img/logo.png"
EMBEDDED site AS embed.FS FROM "static", "templates/*.html"

ON TIMER(5) GOSUB Tick
ON KEY(1) GOSUB Help
TIMER ON
KEY(1) ON
KEY(11) STOP
DO
    k$ = INKEY$
    IF k$ = CHR$(0) + "H" THEN PRINT "up"; POS(0)
LOOP UNTIL k$ = "q"
TIMER STOP
TIMER OFF
KEY(1) OFF
END
Tick:
RETURN
Help:
RETURN
`

func TestFormatLastRowFormsSurvive(t *testing.T) {
	got, err := Format(lastRowForms)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if got != lastRowForms {
		gl, wl := strings.Split(got, "\n"), strings.Split(lastRowForms, "\n")
		for i := 0; i < len(gl) && i < len(wl); i++ {
			if gl[i] != wl[i] {
				t.Errorf("line %d:\n got: %q\nwant: %q", i+1, gl[i], wl[i])
			}
		}
		if len(gl) != len(wl) {
			t.Errorf("got %d lines, want %d", len(gl), len(wl))
		}
	}
	again, _ := Format(got)
	if again != got {
		t.Errorf("not idempotent:\nonce:\n%s\ntwice:\n%s", got, again)
	}
}

func TestFormatLastRowFormsNormalise(t *testing.T) {
	for in, want := range map[string]string{
		"option   implicit":                  "OPTION implicit",
		"on timer ( 2 ) gosub Tick":          "on timer(2) GOSUB Tick",
		"embedded  x$  from  \"a.txt\"":      "embedded x$ FROM \"a.txt\"",
		"key ( 1 )  on":                      "key(1) on",
		"cgo = 5":                            "cgo = 5",
		"  CGO  \nint  x ;\n  end   cgo  ":   "CGO\nint  x ;\nEND CGO",
		"SUB Main()\ncgo\nEND SUB":           "SUB Main()\n    cgo\nEND SUB",
		"cgo\nPRINT 1\n' no END CGO follows": "cgo\nPRINT 1\n' no END CGO follows",
	} {
		got, _ := Format(in + "\n")
		if strings.TrimRight(got, "\n") != want {
			t.Errorf("Format(%q) = %q, want %q", in, strings.TrimRight(got, "\n"), want)
		}
	}
}

// Blocks opened and never closed indent every later line one step more, so
// the output used to grow as the square of the input.
func TestUnclosedBlocksDoNotBlowUpTheOutput(t *testing.T) {
	src := strings.Repeat("IF a THEN\n", 20000)
	out, _ := Format(src)
	if len(out) > 100*len(src) {
		t.Errorf("%d bytes in, %d bytes out", len(src), len(out))
	}
}
