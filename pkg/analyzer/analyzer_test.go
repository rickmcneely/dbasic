package analyzer

import (
	"strings"
	"testing"

	"github.com/zditech/dbasic/pkg/lexer"
	"github.com/zditech/dbasic/pkg/parser"
)

func parse(input string) *parser.Program {
	l := lexer.New(input)
	p := parser.New(l)
	return p.ParseProgram()
}

func TestAnalyzeVariableDeclaration(t *testing.T) {
	input := `DIM x AS INTEGER
DIM name AS STRING
DIM flag AS BOOLEAN`

	program := parse(input)
	a := New()
	symbols, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}

	// Check that variables are defined
	if sym := symbols.Resolve("x"); sym == nil {
		t.Error("expected 'x' to be defined")
	} else if sym.Type.Kind != TypeInteger {
		t.Errorf("expected 'x' to be INTEGER, got %s", sym.Type.String())
	}

	if sym := symbols.Resolve("name"); sym == nil {
		t.Error("expected 'name' to be defined")
	}

	if sym := symbols.Resolve("flag"); sym == nil {
		t.Error("expected 'flag' to be defined")
	}
}

func TestAnalyzeLetStatement(t *testing.T) {
	input := `LET x = 42
LET name = "hello"
LET flag = TRUE`

	program := parse(input)
	a := New()
	symbols, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}

	// Check type inference
	if sym := symbols.Resolve("x"); sym == nil {
		t.Error("expected 'x' to be defined")
	} else if !sym.Type.IsInteger() {
		t.Errorf("expected 'x' to be integer type, got %s", sym.Type.String())
	}

	if sym := symbols.Resolve("name"); sym == nil {
		t.Error("expected 'name' to be defined")
	} else if sym.Type.Kind != TypeString {
		t.Errorf("expected 'name' to be STRING, got %s", sym.Type.String())
	}

	if sym := symbols.Resolve("flag"); sym == nil {
		t.Error("expected 'flag' to be defined")
	} else if sym.Type.Kind != TypeBoolean {
		t.Errorf("expected 'flag' to be BOOLEAN, got %s", sym.Type.String())
	}
}

func TestAnalyzeDuplicateVariable(t *testing.T) {
	input := `DIM x AS INTEGER
DIM x AS STRING`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) == 0 {
		t.Error("expected duplicate variable error")
	}

	found := false
	for _, e := range errors {
		if strings.Contains(e, "already defined") || strings.Contains(e, "duplicate") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected duplicate definition error, got: %v", errors)
	}
}

func TestAnalyzeUndefinedVariable(t *testing.T) {
	input := `SUB Main()
    PRINT undefinedVar
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) == 0 {
		t.Error("expected undefined variable error")
	}

	found := false
	for _, e := range errors {
		if strings.Contains(e, "undefined") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected undefined error, got: %v", errors)
	}
}

func TestAnalyzeTypeMismatch(t *testing.T) {
	input := `DIM x AS INTEGER = "hello"`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) == 0 {
		t.Error("expected type mismatch error")
	}

	found := false
	for _, e := range errors {
		if strings.Contains(e, "type mismatch") || strings.Contains(e, "cannot assign") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected type mismatch error, got: %v", errors)
	}
}

func TestAnalyzeFunctionDeclaration(t *testing.T) {
	input := `FUNCTION Add(a AS INTEGER, b AS INTEGER) AS INTEGER
    RETURN a + b
END FUNCTION`

	program := parse(input)
	a := New()
	symbols, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}

	sym := symbols.Resolve("ADD")
	if sym == nil {
		t.Fatal("expected 'Add' function to be defined")
	}

	if sym.Kind != SymFunction {
		t.Errorf("expected function, got %v", sym.Kind)
	}

	if len(sym.Type.ParamTypes) != 2 {
		t.Errorf("expected 2 parameters, got %d", len(sym.Type.ParamTypes))
	}

	if len(sym.Type.ReturnTypes) != 1 {
		t.Errorf("expected 1 return type, got %d", len(sym.Type.ReturnTypes))
	}
}

func TestAnalyzeSubDeclaration(t *testing.T) {
	input := `SUB PrintMessage(msg AS STRING)
    PRINT msg
END SUB`

	program := parse(input)
	a := New()
	symbols, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}

	sym := symbols.Resolve("PRINTMESSAGE")
	if sym == nil {
		t.Fatal("expected 'PrintMessage' sub to be defined")
	}

	if sym.Kind != SymSub {
		t.Errorf("expected sub, got %v", sym.Kind)
	}
}

func TestAnalyzeFunctionCall(t *testing.T) {
	input := `FUNCTION Add(a AS INTEGER, b AS INTEGER) AS INTEGER
    RETURN a + b
END FUNCTION

SUB Main()
    DIM result AS INTEGER
    result = Add(1, 2)
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

func TestAnalyzeWrongArgumentCount(t *testing.T) {
	input := `FUNCTION Add(a AS INTEGER, b AS INTEGER) AS INTEGER
    RETURN a + b
END FUNCTION

SUB Main()
    DIM result AS INTEGER
    result = Add(1)
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) == 0 {
		t.Error("expected wrong argument count error")
	}
}

// A condition must be something that can be true or false. A number can
// (zero is false, as in every BASIC); a string cannot.
func TestAnalyzeIfCondition(t *testing.T) {
	input := `SUB Main()
    DIM s AS STRING = "five"
    IF s THEN
        PRINT "yes"
    ENDIF
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) == 0 {
		t.Error("expected an error for a STRING used as an IF condition")
	}

	numeric := `SUB Main()
    DIM x AS INTEGER = 5
    IF x THEN
        PRINT "yes"
    ENDIF
END SUB`
	a = New()
	if _, errors := a.Analyze(parse(numeric)); len(errors) != 0 {
		t.Errorf("a number should be accepted as an IF condition, got: %v", errors)
	}
}

func TestAnalyzeForLoop(t *testing.T) {
	input := `SUB Main()
    FOR i = 1 TO 10
        PRINT i
    NEXT
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

func TestAnalyzeForLoopScope(t *testing.T) {
	input := `SUB Main()
    FOR i = 1 TO 10
        PRINT i
    NEXT
    ' i should not be accessible here, but DBasic keeps it in scope
    PRINT i
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	// FOR loop variable should be accessible after the loop in BASIC
	// This is different from languages like C
	// Note: Current implementation may or may not allow this
	_ = errors
}

func TestAnalyzeWhileLoop(t *testing.T) {
	input := `SUB Main()
    DIM x AS INTEGER = 10
    WHILE x > 0
        x = x - 1
    WEND
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

func TestAnalyzeChannelOperations(t *testing.T) {
	input := `DIM ch AS CHAN OF INTEGER
SEND 42 TO ch
DIM x AS INTEGER
RECEIVE x FROM ch`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

func TestAnalyzeChannelTypeMismatch(t *testing.T) {
	input := `DIM ch AS CHAN OF INTEGER
SEND "hello" TO ch`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) == 0 {
		t.Error("expected channel type mismatch error")
	}
}

func TestAnalyzePointerType(t *testing.T) {
	input := `DIM x AS INTEGER = 42
DIM ptr AS POINTER TO INTEGER`

	program := parse(input)
	a := New()
	symbols, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}

	sym := symbols.Resolve("ptr")
	if sym == nil {
		t.Fatal("expected 'ptr' to be defined")
	}

	if sym.Type.Kind != TypePointer {
		t.Errorf("expected pointer type, got %s", sym.Type.String())
	}
}

func TestAnalyzeImport(t *testing.T) {
	input := `IMPORT "fmt"
IMPORT "net/http" AS http`

	program := parse(input)
	a := New()
	symbols, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}

	// Check that imports are registered
	if symbols.GetImport("fmt") == nil {
		t.Error("expected 'fmt' import to be registered")
	}

	if symbols.GetImport("http") == nil {
		t.Error("expected 'http' import alias to be registered")
	}
}

func TestAnalyzeMultipleReturnValues(t *testing.T) {
	input := `FUNCTION Divide(a AS INTEGER, b AS INTEGER) AS (INTEGER, BOOLEAN)
    IF b = 0 THEN
        RETURN 0, FALSE
    ENDIF
    RETURN a / b, TRUE
END FUNCTION

SUB Main()
    DIM result AS INTEGER
    DIM ok AS BOOLEAN
    result, ok = Divide(10, 2)
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

func TestAnalyzeArithmeticOperators(t *testing.T) {
	input := `SUB Main()
    DIM a AS INTEGER = 5 + 3
    DIM b AS INTEGER = 10 - 2
    DIM c AS INTEGER = 4 * 2
    DIM d AS INTEGER = 8 / 2
    DIM e AS INTEGER = 10 MOD 3
    DIM f AS DOUBLE = 2 ^ 3
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

func TestAnalyzeStringConcatenation(t *testing.T) {
	input := `SUB Main()
    DIM s AS STRING = "Hello" & " " & "World"
    DIM t AS STRING = "A" + "B"
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

func TestAnalyzeLogicalOperators(t *testing.T) {
	input := `SUB Main()
    DIM a AS BOOLEAN = TRUE AND FALSE
    DIM b AS BOOLEAN = TRUE OR FALSE
    DIM c AS BOOLEAN = NOT TRUE
    DIM d AS BOOLEAN = TRUE XOR FALSE
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

func TestAnalyzeComparisonOperators(t *testing.T) {
	input := `SUB Main()
    DIM a AS BOOLEAN = 5 > 3
    DIM b AS BOOLEAN = 5 < 10
    DIM c AS BOOLEAN = 5 >= 5
    DIM d AS BOOLEAN = 5 <= 5
    DIM e AS BOOLEAN = 5 = 5
    DIM f AS BOOLEAN = 5 <> 3
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

func TestAnalyzeArrayType(t *testing.T) {
	input := `DIM arr(10) AS INTEGER`

	program := parse(input)
	a := New()
	symbols, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}

	sym := symbols.Resolve("arr")
	if sym == nil {
		t.Fatal("expected 'arr' to be defined")
	}
}

func TestAnalyzeJSONType(t *testing.T) {
	input := `DIM data AS JSON = {"name": "John", "age": 30}

SUB Main()
    PRINT data.name
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

func TestHasMain(t *testing.T) {
	tests := []struct {
		input   string
		hasMain bool
	}{
		{`SUB Main()
END SUB`, true},
		{`SUB Other()
END SUB`, false},
		{`DIM x AS INTEGER`, false},
	}

	for i, tt := range tests {
		program := parse(tt.input)
		a := New()
		a.Analyze(program)

		if a.HasMain() != tt.hasMain {
			t.Errorf("test[%d]: expected HasMain()=%v, got %v", i, tt.hasMain, a.HasMain())
		}
	}
}

func TestAnalyzeLabel(t *testing.T) {
	input := `SUB Main()
start:
    PRINT "Hello"
    GOTO start
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

func TestAnalyzeSelectCase(t *testing.T) {
	input := `SUB Main()
    DIM x AS INTEGER = 2
    SELECT CASE x
    CASE 1
        PRINT "one"
    CASE 2
        PRINT "two"
    CASE ELSE
        PRINT "other"
    END SELECT
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}
}

// TestAnalyzeDimArrayIndexing covers the regression where
// `DIM xs(N) AS T` recorded xs as the scalar T instead of a slice of T,
// causing later xs[i] reads/writes to fail with "cannot index type T".
func TestAnalyzeDimArrayIndexing(t *testing.T) {
	input := `SUB Main()
    DIM xs(5) AS INTEGER
    xs[0] = 42
    PRINT xs[0]
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors for DIM xs(5) AS INTEGER + xs[i]: %v", errors)
	}
}

// TestAnalyzeDimArrayWithStringElement makes sure the array-wrap works
// for non-numeric element types too.
func TestAnalyzeDimArrayWithStringElement(t *testing.T) {
	input := `SUB Main()
    DIM names(3) AS STRING
    names[0] = "alice"
    PRINT names[0]
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors for DIM names(3) AS STRING + names[i]: %v", errors)
	}
}

// TestAnalyzeDimArrayElementTypeChecked confirms the array element type
// is enforced — assigning a string into a slice-of-int slot must error.
func TestAnalyzeDimArrayElementTypeChecked(t *testing.T) {
	input := `SUB Main()
    DIM xs(5) AS INTEGER
    xs[0] = "not an int"
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) == 0 {
		t.Error("expected type-mismatch error assigning STRING into INTEGER slice element")
	}
}

// TestAnalyzeRecursiveType covers the two-pass TYPE registration that
// lets a struct field reference its own type via a pointer slice
// (linked-list / tree-node shape). Before the predeclare pass, this
// tripped "unknown type: NODE" because field resolution ran before
// the type itself was registered.
func TestAnalyzeRecursiveType(t *testing.T) {
	input := `TYPE Node
    DIM Name AS STRING
    DIM Children AS []POINTER TO Node
END TYPE

SUB Main()
    DIM n AS Node
    n.Name = "root"
    PRINT n.Name
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors for recursive TYPE: %v", errors)
	}
}

// TestAnalyzeMutualRecursiveTypes covers two types that reference each
// other — declaration order shouldn't matter once name predeclaration
// is in place.
func TestAnalyzeMutualRecursiveTypes(t *testing.T) {
	input := `TYPE Listing
    DIM Owner AS POINTER TO Person
END TYPE

TYPE Person
    DIM Name     AS STRING
    DIM Listings AS []POINTER TO Listing
END TYPE

SUB Main()
    DIM p AS Person
    p.Name = "alice"
    PRINT p.Name
END SUB`

	program := parse(input)
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) > 0 {
		t.Errorf("unexpected errors for mutually recursive TYPEs: %v", errors)
	}
}

// --- RETURN-statement signature checking (analyzeReturnStatement) ---------

func returnCheckErrors(t *testing.T, src string) []string {
	t.Helper()
	_, errs := New().Analyze(parse(src))
	return errs
}

func hasReturnError(errs []string) bool {
	for _, e := range errs {
		if strings.Contains(e, "return type mismatch") ||
			strings.Contains(e, "wrong number of return values") ||
			strings.Contains(e, "RETURN with a value inside a SUB") {
			return true
		}
	}
	return false
}

func TestReturnTypeMismatch(t *testing.T) {
	errs := returnCheckErrors(t, `FUNCTION F() AS INTEGER
RETURN "hello"
END FUNCTION`)
	if !hasReturnError(errs) {
		t.Errorf("expected a return type mismatch error, got: %v", errs)
	}
}

func TestReturnWrongCount(t *testing.T) {
	errs := returnCheckErrors(t, `FUNCTION F() AS (INTEGER, STRING)
RETURN 5
END FUNCTION`)
	if !hasReturnError(errs) {
		t.Errorf("expected a wrong-count return error, got: %v", errs)
	}
}

func TestReturnValueFromSub(t *testing.T) {
	errs := returnCheckErrors(t, `SUB S()
RETURN 5
END SUB`)
	if !hasReturnError(errs) {
		t.Errorf("expected a 'value from SUB' error, got: %v", errs)
	}
}

func TestReturnValidDoesNotError(t *testing.T) {
	// Correct return, bare early-exit return, and tuple forwarding
	// (RETURN of a single multi-value call) must all pass clean.
	errs := returnCheckErrors(t, `FUNCTION Pair() AS (INTEGER, INTEGER)
RETURN 1, 2
END FUNCTION
FUNCTION Wrap() AS (INTEGER, INTEGER)
RETURN Pair()
END FUNCTION
FUNCTION Clamp(n AS INTEGER) AS INTEGER
IF n < 0 THEN RETURN 0
RETURN n
END FUNCTION
SUB Early(x AS INTEGER)
IF x = 0 THEN RETURN
END SUB`)
	if hasReturnError(errs) {
		t.Errorf("valid returns flagged a return error: %v", errs)
	}
}

// --- CONTINUE -------------------------------------------------------------

func TestAnalyzeContinueOutsideLoop(t *testing.T) {
	program := parse("SUB Main()\nCONTINUE\nEND SUB")
	a := New()
	_, errors := a.Analyze(program)

	if len(errors) == 0 {
		t.Fatal("expected an error for CONTINUE outside a loop")
	}
	if !strings.Contains(errors[0], "CONTINUE") {
		t.Errorf("error should mention CONTINUE, got: %v", errors[0])
	}
}

func TestAnalyzeContinueInsideLoops(t *testing.T) {
	inputs := []string{
		"SUB Main()\nDIM i AS INTEGER\nFOR i = 1 TO 3\nCONTINUE FOR\nNEXT\nEND SUB",
		"SUB Main()\nDIM b AS BOOLEAN = TRUE\nWHILE b\nCONTINUE WHILE\nWEND\nEND SUB",
		"SUB Main()\nDIM b AS BOOLEAN = TRUE\nDO\nCONTINUE DO\nLOOP WHILE b\nEND SUB",
	}
	for _, in := range inputs {
		a := New()
		_, errors := a.Analyze(parse(in))
		for _, e := range errors {
			if strings.Contains(e, "CONTINUE") {
				t.Errorf("unexpected CONTINUE error for %q: %s", in, e)
			}
		}
	}
}

// A lambda is a separate function, so a CONTINUE in its body has no loop to
// continue even when the lambda itself sits inside one.
func TestAnalyzeContinueInsideLambdaInLoop(t *testing.T) {
	input := `IMPORT "sort" AS sort
SUB Main()
DIM nums AS []INTEGER = []INTEGER{3, 1, 2}
DIM i AS INTEGER
FOR i = 1 TO 3
sort.Slice(nums, FUNCTION(a AS INTEGER, b AS INTEGER) AS BOOLEAN
CONTINUE
END FUNCTION)
NEXT
END SUB`

	a := New()
	_, errors := a.Analyze(parse(input))

	var got bool
	for _, e := range errors {
		if strings.Contains(e, "CONTINUE") {
			got = true
		}
	}
	if !got {
		t.Errorf("expected a CONTINUE error inside a lambda, got: %v", errors)
	}
}

// --- built-ins and the programs that shadow them ---------------------------

// A program may define a function with the same name as a built-in, and its
// own wins. Without this, adding a builtin broke every existing program that
// happened to use that name -- JoinPath/BaseName/DirName collided with
// DBtui's own joinPath/baseName/dirName the moment they were registered.
func TestUserFunctionShadowsBuiltin(t *testing.T) {
	input := `FUNCTION joinPath(a AS STRING, b AS STRING) AS STRING
RETURN a & b
END FUNCTION

SUB Main()
DIM s AS STRING = joinPath("x", "y")
END SUB`

	a := New()
	_, errors := a.Analyze(parse(input))
	for _, e := range errors {
		if strings.Contains(e, "duplicate") {
			t.Errorf("a program should be allowed its own joinPath: %s", e)
		}
	}
}

// Two functions of the user's own with the same name is still an error.
func TestDuplicateUserFunctionsStillRejected(t *testing.T) {
	input := `SUB Twice()
END SUB
SUB Twice()
END SUB`

	a := New()
	_, errors := a.Analyze(parse(input))

	var found bool
	for _, e := range errors {
		if strings.Contains(e, "duplicate") || strings.Contains(e, "already defined") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a duplicate-definition error, got: %v", errors)
	}
}

// A nil program means parsing already failed. Say so rather than panicking.
func TestAnalyzeNilProgramDoesNotPanic(t *testing.T) {
	a := New()
	_, errors := a.Analyze(nil)
	if len(errors) == 0 {
		t.Error("expected an error for a nil program")
	}
}

// analyzeFull parses and analyses a whole program the way the compiler
// does, and returns the errors.
func analyzeFull(t *testing.T, src string) []string {
	t.Helper()
	p := parser.New(lexer.New(src))
	program := p.ParseProgram()
	p.WrapTopLevel(program)
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("does not parse: %v", errs)
	}
	a := New()
	_, errs := a.Analyze(program)
	return errs
}

// Mistakes in the Go-facing notation are reported by DBasic, in its own
// words, rather than left for the Go build to trip over.
func TestAnalyzeGoNotationErrors(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"exit to a label no loop has",
			"SUB Main()\nFOR i = 1 TO 3\nEXIT FOR outer\nNEXT\nEND SUB\n", "no loop around this statement is labelled outer"},
		{"continue to a label that is not on a loop",
			"SUB Main()\nouter:\nPRINT 1\nFOR i = 1 TO 3\nCONTINUE outer\nNEXT\nEND SUB\n", "no loop around this statement is labelled outer"},
		{"a label does not reach into a lambda",
			"SUB Main()\nouter:\nFOR i = 1 TO 3\nDIM f = SUB()\nFOR j = 1 TO 2\nEXIT FOR outer\nNEXT\nEND SUB\nNEXT\nEND SUB\n",
			"no loop around this statement is labelled outer"},
		{"fallthrough in the last case",
			"SUB Main()\nDIM x AS INTEGER\nSELECT CASE x\nCASE 1\nFALLTHROUGH\nEND SELECT\nEND SUB\n", "FALLTHROUGH must be the last statement"},
		{"fallthrough in the middle of a case",
			"SUB Main()\nDIM x AS INTEGER\nSELECT CASE x\nCASE 1\nFALLTHROUGH\nPRINT 1\nCASE 2\nEND SELECT\nEND SUB\n", "FALLTHROUGH must be the last statement"},
		{"fallthrough outside a select",
			"SUB Main()\nFALLTHROUGH\nEND SUB\n", "FALLTHROUGH must be the last statement"},
		{"a rune of two characters",
			"SUB Main()\nDIM r AS RUNE = RUNE(\"ab\")\nEND SUB\n", "needs exactly one character"},
		{"a byte that is not one byte",
			"SUB Main()\nDIM b AS BYTE = BYTE(\"é\")\nEND SUB\n", "needs exactly one single-byte character"},
		{"two variables over a one-value iterator",
			"SUB Main()\nDIM seq AS SUB(FUNCTION(INTEGER) AS BOOLEAN)\nFOR EACH a, b IN seq\nNEXT\nEND SUB\n", "takes one variable, not two"},
		{"MOD= on a fraction",
			"SUB Main()\nDIM d AS DOUBLE\nd MOD= 2\nEND SUB\n", "MOD= works on whole numbers"},
		{"an alias of itself",
			"TYPE Circular = Circular\nSUB Main()\nEND SUB\n", "cannot be another name for itself"},
		{"a map literal with the wrong kind of key",
			"SUB Main()\nDIM m = MAP OF STRING TO INTEGER{1: 2}\nEND SUB\n", "map key type mismatch"},
		{"a field the generic type does not have",
			"TYPE Box(OF T)\nItem AS T\nEND TYPE\nSUB Main()\nDIM b = Box OF INTEGER{Wrong: 1}\nEND SUB\n", "has no field Wrong"},
		{"a full slice of a string",
			"SUB Main()\nDIM s AS STRING\nDIM t = s[0:1:2]\nEND SUB\n", "cannot be sliced with a capacity limit"},
	}
	for _, c := range cases {
		errs := analyzeFull(t, c.src)
		if !strings.Contains(strings.Join(errs, "\n"), c.want) {
			t.Errorf("%s: want an error containing %q, got %v", c.name, c.want, errs)
		}
	}
}

// ...and the correct forms are accepted.
func TestAnalyzeGoNotationAccepted(t *testing.T) {
	src := `TYPE Meters = DOUBLE
TYPE Inner
    N AS INTEGER
END TYPE
TYPE Outer
    EMBED POINTER TO Inner
END TYPE
TYPE MyErr
    Code AS INTEGER
END TYPE
FUNCTION (e AS POINTER TO MyErr) Error() AS STRING
    RETURN "bad"
END FUNCTION
FUNCTION (e AS POINTER TO MyErr) Next() AS BOOLEAN
    RETURN FALSE
END FUNCTION
FUNCTION Fail() AS ERROR
    RETURN @MyErr{Code: 1}
END FUNCTION
CONST Limit AS BYTE = 7
SUB Main()
    DIM o AS Outer = Outer{Inner: @Inner{N: 1}}
    DIM m AS Meters = 2
    DIM d AS DOUBLE = m / 2.0
    DIM e AS ERROR = @MyErr{}
    DIM f = MyErr.Next
    DIM xs = [3]INTEGER{1, 2, 3}
    DIM cut = xs[0:1:2]
    DIM z AS COMPLEX128 = Complex(1, 2) * Complex(0, 1)
    DIM n AS INTEGER = +5
    n MOD= 3
    n <<= 2
    n++
    outer:
    FOR i = 1 TO 3
        FOR j = 1 TO 3
            SELECT CASE j
                CASE 1
                    FALLTHROUGH
                CASE 2
                    CONTINUE outer
                CASE ELSE
                    EXIT FOR outer
            END SELECT
        NEXT
    NEXT
    PRINT i; " "; o.N; d; Real(z); cut[0]; f(@MyErr{}); Limit; e = NIL
END SUB
`
	if errs := analyzeFull(t, src); len(errs) > 0 {
		t.Errorf("unexpected errors:\n%s", strings.Join(errs, "\n"))
	}
}

// Analyzers are made on several goroutines at once -- by parallel tests and
// by the language server -- so making one must not touch shared state
// without a lock. Run with -race, this used to fail (and without it, to die
// now and then with "concurrent map read and map write").
func TestNewIsSafeToCallConcurrently(t *testing.T) {
	done := make(chan int, 16)
	for i := 0; i < 16; i++ {
		go func() {
			a := New()
			_, errs := a.Analyze(parse("DIM x AS INTEGER\n"))
			done <- len(errs) + len(BuiltinNames())*0
		}()
	}
	for i := 0; i < 16; i++ {
		if n := <-done; n != 0 {
			t.Errorf("unexpected errors from a concurrent analysis")
		}
	}
}
