package codegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ONERR GOTO stays the plain rewrite it has always been -- a test and a
// jump after a call that hands back an ERROR. Only the classic spelling
// with a handler that can RESUME brings in the trapping machinery.
func TestTrappingOnlyWhereAsked(t *testing.T) {
	plain := `IMPORT "os"
SUB Main()
    DIM data AS []BYTE, err AS ERROR
    ONERR GOTO Failed
    data, err = os.ReadFile("x")
    PRINT LEN(data)
    RETURN
Failed:
    PRINT "failed"
END SUB
`
	goCode, errs := compileFull(plain, "plain.dbas")
	if len(errs) > 0 {
		t.Fatalf("does not compile:\n%s", strings.Join(errs, "\n"))
	}
	if strings.Contains(goCode, "dbTry") || strings.Contains(goCode, "recover()") {
		t.Errorf("ONERR GOTO brought in run-time trapping:\n%s", goCode)
	}
	if !strings.Contains(goCode, "if err != nil { goto Failed }") {
		t.Errorf("ONERR GOTO is no longer the plain test-and-jump:\n%s", goCode)
	}

	classic := `DIM z AS INTEGER, q AS INTEGER
ON ERROR GOTO Handler
q = 10 \ z
PRINT q
END
Handler:
RESUME NEXT
`
	goCode, errs = compileFull(classic, "classic.dbas")
	if len(errs) > 0 {
		t.Fatalf("does not compile:\n%s", strings.Join(errs, "\n"))
	}
	for _, want := range []string{"dbTry(dbOnErr != nil, func() {", "dbOnErr = dbErr_HANDLER", "return dbResume(1)"} {
		if !strings.Contains(goCode, want) {
			t.Errorf("ON ERROR GOTO ... RESUME: generated Go lacks %q:\n%s", want, goCode)
		}
	}
}

// A fixed-length string is kept to its length wherever it is assigned, and
// a record's field carries its length where the record helpers find it.
func TestFixedLengthStringIsKeptToLength(t *testing.T) {
	src := `TYPE Rec
    nm AS STRING * 4 ` + "`json:\"name\"`" + `
END TYPE
DIM s AS STRING * 6, r AS Rec, names(2) AS STRING * 3
s = "abc"
s &= "def"
r.nm = s
names(1) = s
LINE INPUT s
`
	goCode, errs := compileFull(src, "fixed.dbas")
	if len(errs) > 0 {
		t.Fatalf("does not compile:\n%s", strings.Join(errs, "\n"))
	}
	for _, want := range []string{
		"Nm string `json:\"name\" db:\"4\"`",
		`s string = dbFix("", 6)`,
		"r Rec = dbNew[Rec]()",
		`s = dbFix("abc", 6)`,
		"r.Nm = dbFix(s, 4)",
		"dbFix(s, 3)",
		`dbFix(LineInput(""), 6)`,
	} {
		want = strings.ReplaceAll(want, "Nm", "nm")
		if !strings.Contains(goCode, want) {
			t.Errorf("generated Go lacks %q:\n%s", want, goCode)
		}
	}
}

// The same source always gives the same Go, with the classic features too.
func TestClassicEmitIsDeterministic(t *testing.T) {
	sources, _ := filepath.Glob(filepath.Join("testdata", "conformance", "basic_*.dbas"))
	if len(sources) == 0 {
		t.Fatal("no conformance programs found")
	}
	for _, path := range sources {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		first, errs := compileFull(string(src), filepath.Base(path))
		if len(errs) > 0 {
			t.Fatalf("%s does not compile:\n%s", path, strings.Join(errs, "\n"))
		}
		for i := 0; i < 5; i++ {
			if again, _ := compileFull(string(src), filepath.Base(path)); again != first {
				t.Fatalf("%s: the generated Go changed from one run to the next", path)
			}
		}
	}
}

// Nothing a classic statement takes from the source reaches the Go except
// as a quoted string, a number or a sanitised name.
func TestClassicStatementsCannotCarryCode(t *testing.T) {
	src := "DIM t$\n" +
		"10 ON ERROR GOTO Handler\n" +
		"OPEN \"a\\\"; os.Exit(3); //\" FOR RANDOM AS #1 LEN = 8\n" +
		"FIELD #1, 8 AS t$\n" +
		"NAME \"x\\\"+os.Args[0]+\\\"\" AS \"y\"\n" +
		"SHELL \"echo `id`\"\n" +
		"END\n" +
		"Handler:\n" +
		"RESUME 10\n"
	goCode, errs := compileFull(src, "inject.dbas")
	if len(errs) > 0 {
		t.Fatalf("does not compile:\n%s", strings.Join(errs, "\n"))
	}
	for _, line := range strings.Split(goCode, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "os.Exit(3)") || strings.Contains(line, "+os.Args[0]+") && !strings.Contains(line, `\"+os.Args[0]+\"`) {
			t.Errorf("source text reached the Go as code: %s", line)
		}
	}
	if !strings.Contains(goCode, `dbOpen("a\"; os.Exit(3); //", "RANDOM", 1, int(8))`) {
		t.Errorf("the file name is not a quoted string in:\n%s", goCode)
	}
}
