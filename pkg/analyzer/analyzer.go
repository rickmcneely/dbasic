package analyzer

import (
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/zditech/dbasic/pkg/lexer"
	"github.com/zditech/dbasic/pkg/parser"
)

// Analyzer performs semantic analysis on the AST
type Analyzer struct {
	symbols *SymbolTable
	types   *TypeRegistry
	errors  []string
	program *parser.Program
	lines   []string // source lines for error context

	// Enclosing-function return signature, for RETURN checking. Set on
	// entry to each SUB/FUNCTION/METHOD/lambda body and restored on exit
	// (so nested function literals work). inFunctionBody distinguishes a
	// SUB (zero return types) from top-level code (no enclosing function).
	currentReturnTypes []*Type
	inFunctionBody     bool

	// How many loops enclose the statement being analysed. CONTINUE is only
	// legal inside a loop, and this is how we know.
	loopDepth int

	// Side tables for the code generator (see Info).
	info *Info

	// Type parameters of the generic routine being analysed, upper-cased
	// name -> the name as declared. Inside it, `T` is a type.
	typeParams map[string]string

	// Labels of the loops around the statement being analysed ("" for a
	// loop with none), and the label waiting for the loop that follows it.
	loopLabels   []string
	pendingLabel string

	// The FALLTHROUGH statements that sit where one may: last in a CASE
	// that has another CASE after it.
	fallthroughOK map[*parser.FallthroughStatement]bool

	// dotImport is set when the program has an `IMPORT . "pkg"`: a name the
	// program does not define may then come from that package.
	dotImport bool

	// said holds the messages already reported, for the checks that are
	// reached more than once for the same piece of source.
	said map[string]bool

	// implicit is set by OPTION IMPLICIT, and home is then the routine
	// whose undeclared names become its variables (analyzer_implicit.go).
	implicit bool
	home     *implicitHome
}

// New creates a new Analyzer
func New() *Analyzer {
	a := &Analyzer{
		symbols: NewSymbolTable(),
		types:   NewTypeRegistry(),
		errors:  []string{},
		info: &Info{
			ExprTypes:     map[parser.Expression]*Type{},
			BuiltinValues: map[*parser.Identifier]bool{},
		},
	}
	a.registerBuiltins()
	return a
}

// registerBuiltins adds built-in runtime functions to the symbol table
func (a *Analyzer) registerBuiltins() {
	// String functions
	a.addBuiltin("Len", []*Type{StringType}, []*Type{IntegerType})
	a.addBuiltin("Left", []*Type{StringType, IntegerType}, []*Type{StringType})
	a.addBuiltin("Right", []*Type{StringType, IntegerType}, []*Type{StringType})
	a.addBuiltin("Mid", []*Type{StringType, IntegerType, IntegerType}, []*Type{StringType})
	a.addBuiltin("Instr", []*Type{StringType, StringType}, []*Type{IntegerType})
	a.addBuiltin("UCase", []*Type{StringType}, []*Type{StringType})
	a.addBuiltin("LCase", []*Type{StringType}, []*Type{StringType})
	a.addBuiltin("Trim", []*Type{StringType}, []*Type{StringType})
	a.addBuiltin("LTrim", []*Type{StringType}, []*Type{StringType})
	a.addBuiltin("RTrim", []*Type{StringType}, []*Type{StringType})
	a.addBuiltin("Replace", []*Type{StringType, StringType, StringType}, []*Type{StringType})
	a.addBuiltin("Str", []*Type{AnyType}, []*Type{StringType})
	a.addBuiltin("Val", []*Type{StringType}, []*Type{DoubleType})
	a.addBuiltin("Asc", []*Type{StringType}, []*Type{IntegerType})
	a.addBuiltin("Chr", []*Type{IntegerType}, []*Type{StringType})
	a.addBuiltin("Space", []*Type{IntegerType}, []*Type{StringType})
	a.addBuiltin("Join", []*Type{NewSliceType(StringType), StringType}, []*Type{StringType})
	a.addBuiltin("Split", []*Type{StringType, StringType}, []*Type{NewSliceType(StringType)})
	a.addBuiltin("Reverse", []*Type{StringType}, []*Type{StringType})
	a.addBuiltin("InstrRev", []*Type{StringType, StringType}, []*Type{IntegerType})
	a.addBuiltin("Hex", []*Type{LongType}, []*Type{StringType})
	a.addBuiltin("Oct", []*Type{LongType}, []*Type{StringType})
	a.addBuiltin("Bin", []*Type{LongType}, []*Type{StringType})
	a.addBuiltin("ArrayLen", []*Type{AnyType}, []*Type{IntegerType})

	// Reading from the keyboard
	a.addBuiltin("Input", []*Type{StringType}, []*Type{StringType})
	a.addBuiltin("InputInt", []*Type{StringType}, []*Type{LongType})
	a.addBuiltin("InputFloat", []*Type{StringType}, []*Type{DoubleType})

	// Files and folders. These mirror what the runtime actually does, so
	// the ones that can fail hand back an ERROR you can check -- or leave
	// to ONERR.
	a.addBuiltin("DirExists", []*Type{StringType}, []*Type{BooleanType})
	a.addBuiltin("CopyFile", []*Type{StringType, StringType}, []*Type{ErrorType})
	a.addBuiltin("ListDir", []*Type{StringType}, []*Type{NewSliceType(StringType), ErrorType})
	a.addBuiltin("GetCwd", []*Type{}, []*Type{StringType})
	a.addBuiltin("SetCwd", []*Type{StringType}, []*Type{ErrorType})
	a.addBuiltin("BaseName", []*Type{StringType}, []*Type{StringType})
	a.addBuiltin("DirName", []*Type{StringType}, []*Type{StringType})
	a.addVariadicBuiltin("JoinPath", []*Type{StringType}, []*Type{StringType})

	// The world outside the program
	a.addBuiltin("Environ", []*Type{StringType}, []*Type{StringType})
	a.addBuiltin("SetEnviron", []*Type{StringType, StringType}, []*Type{ErrorType})
	a.addBuiltin("GetArgs", []*Type{}, []*Type{NewSliceType(StringType)})
	a.addBuiltin("Exit", []*Type{IntegerType}, []*Type{})
	a.addBuiltin("Weekday", []*Type{}, []*Type{IntegerType})

	// Type conversion
	a.addBuiltin("Int", []*Type{AnyType}, []*Type{IntegerType})
	a.addBuiltin("Lng", []*Type{AnyType}, []*Type{LongType})
	a.addBuiltin("Sng", []*Type{AnyType}, []*Type{SingleType})
	a.addBuiltin("Dbl", []*Type{AnyType}, []*Type{DoubleType})
	a.addBuiltin("Bool", []*Type{AnyType}, []*Type{BooleanType})
	// Unsigned-int casts. These actually return Go uint8/16/32/64 at
	// runtime — the declared IntegerType is a small lie that holds
	// up only when the result flows directly into a Go API expecting
	// that exact unsigned type (e.g. pty.Winsize.Rows is uint16, so
	// `ws.Rows = Uint16(rows)` compiles). Do NOT DIM a variable AS
	// INTEGER from a UintN call — Go won't accept uint64 in an int slot.
	a.addBuiltin("Uint8", []*Type{AnyType}, []*Type{IntegerType})
	a.addBuiltin("Uint16", []*Type{AnyType}, []*Type{IntegerType})
	a.addBuiltin("Uint32", []*Type{AnyType}, []*Type{IntegerType})
	a.addBuiltin("Uint64", []*Type{AnyType}, []*Type{IntegerType})

	// Bitwise operations. DBasic's AND/OR/XOR are logical-only, so
	// these are the bitwise siblings. Operands flow through Int() so
	// values from named external types (vt10x.Color, etc.) work.
	a.addBuiltin("BitAnd", []*Type{AnyType, AnyType}, []*Type{IntegerType})
	a.addBuiltin("BitOr", []*Type{AnyType, AnyType}, []*Type{IntegerType})
	a.addBuiltin("BitXor", []*Type{AnyType, AnyType}, []*Type{IntegerType})
	a.addBuiltin("BitNot", []*Type{AnyType}, []*Type{IntegerType})
	a.addBuiltin("BitAndNot", []*Type{AnyType, AnyType}, []*Type{IntegerType})
	a.addBuiltin("BitShl", []*Type{AnyType, AnyType}, []*Type{IntegerType})
	a.addBuiltin("BitShr", []*Type{AnyType, AnyType}, []*Type{IntegerType})

	// Byte functions
	a.addBuiltin("Encode", []*Type{StringType}, []*Type{BytesType})
	a.addBuiltin("Decode", []*Type{BytesType}, []*Type{StringType})
	a.addBuiltin("MakeBytes", []*Type{IntegerType}, []*Type{BytesType})
	a.addBuiltin("LenBytes", []*Type{BytesType}, []*Type{IntegerType})

	// Math functions
	a.addBuiltin("Abs", []*Type{DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Sqr", []*Type{DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Sin", []*Type{DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Cos", []*Type{DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Tan", []*Type{DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Atn", []*Type{DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Atn2", []*Type{DoubleType, DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Log", []*Type{DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Log10", []*Type{DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Exp", []*Type{DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Pow", []*Type{DoubleType, DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Sgn", []*Type{DoubleType}, []*Type{IntegerType})
	a.addBuiltin("Fix", []*Type{DoubleType}, []*Type{LongType})
	a.addBuiltin("Floor", []*Type{DoubleType}, []*Type{LongType})
	a.addBuiltin("Ceil", []*Type{DoubleType}, []*Type{LongType})
	a.addBuiltin("Round", []*Type{DoubleType}, []*Type{LongType})
	a.addBuiltin("Min", []*Type{DoubleType, DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Max", []*Type{DoubleType, DoubleType}, []*Type{DoubleType})
	a.addBuiltin("Clamp", []*Type{DoubleType, DoubleType, DoubleType}, []*Type{DoubleType})
	a.addBuiltin("PI", []*Type{}, []*Type{DoubleType})

	// Random functions
	a.addBuiltin("Rnd", []*Type{}, []*Type{DoubleType})
	a.addBuiltin("RndInt", []*Type{IntegerType}, []*Type{IntegerType})
	a.addBuiltin("RndRange", []*Type{IntegerType, IntegerType}, []*Type{IntegerType})
	a.addBuiltin("Randomize", []*Type{LongType}, []*Type{})

	// Date/Time functions
	a.addBuiltin("Timer", []*Type{}, []*Type{DoubleType})
	a.addBuiltin("Now", []*Type{}, []*Type{LongType})
	a.addBuiltin("Date", []*Type{}, []*Type{StringType})
	a.addBuiltin("Year", []*Type{}, []*Type{IntegerType})
	a.addBuiltin("Month", []*Type{}, []*Type{IntegerType})
	a.addBuiltin("Day", []*Type{}, []*Type{IntegerType})
	a.addBuiltin("Hour", []*Type{}, []*Type{IntegerType})
	a.addBuiltin("Minute", []*Type{}, []*Type{IntegerType})
	a.addBuiltin("Second", []*Type{}, []*Type{IntegerType})
	a.addBuiltin("Sleep", []*Type{IntegerType}, []*Type{})

	// File functions
	a.addBuiltin("FileExists", []*Type{StringType}, []*Type{BooleanType})
	a.addBuiltin("ReadFile", []*Type{StringType}, []*Type{StringType})
	a.addBuiltin("WriteFile", []*Type{StringType, StringType}, []*Type{})
	a.addBuiltin("AppendFile", []*Type{StringType, StringType}, []*Type{})
	a.addBuiltin("DeleteFile", []*Type{StringType}, []*Type{})
	a.addBuiltin("MkDir", []*Type{StringType}, []*Type{})
	a.addBuiltin("RmDir", []*Type{StringType}, []*Type{})

	// Shell/exec functions
	a.addBuiltin("Shell", []*Type{StringType}, []*Type{StringType, IntegerType, StringType})                 // Shell(cmd) -> (output, exitCode, error)
	a.addBuiltin("ShellExec", []*Type{StringType, StringType}, []*Type{StringType, IntegerType, StringType}) // ShellExec(program, args) -> (output, exitCode, error)
	a.addBuiltin("ShellStart", []*Type{StringType}, []*Type{IntegerType, StringType})                        // ShellStart(cmd) -> (pid, error) - run in background

	// Printf functions (variadic - additional args not type-checked)
	a.addVariadicBuiltin("Printf", []*Type{StringType}, []*Type{})            // fmt.Printf(format, args...)
	a.addVariadicBuiltin("Sprintf", []*Type{StringType}, []*Type{StringType}) // fmt.Sprintf(format, args...)

	// Error functions
	a.addBuiltin("NewError", []*Type{StringType}, []*Type{ErrorType})             // errors.New(message)
	a.addVariadicBuiltin("Errorf", []*Type{StringType}, []*Type{ErrorType})       // fmt.Errorf(format, args...)
	a.addBuiltin("WrapError", []*Type{ErrorType, StringType}, []*Type{ErrorType}) // Wrap error with context

	// JSON functions
	a.addBuiltin("JSONParse", []*Type{StringType}, []*Type{JSONType})
	a.addBuiltin("JSONStringify", []*Type{JSONType}, []*Type{StringType})
	a.addBuiltin("JSONPretty", []*Type{JSONType}, []*Type{StringType})
	a.addBuiltin("JSONGet", []*Type{JSONType, StringType}, []*Type{AnyType})
	a.addBuiltin("JSONSet", []*Type{JSONType, StringType, AnyType}, []*Type{})

	// Struct/JSON conversion functions
	a.addBuiltin("StructToJSON", []*Type{AnyType}, []*Type{JSONType})
	a.addBuiltin("JSONToStruct", []*Type{JSONType, AnyType}, []*Type{AnyType})

	// Classic conversions. CInt rounds to the nearest whole number, as it
	// always has; the others are the familiar names for Lng/Sng/Dbl/Str/Bool.
	a.addBuiltin("CInt", []*Type{AnyType}, []*Type{IntegerType})
	a.addBuiltin("CLng", []*Type{AnyType}, []*Type{LongType})
	a.addBuiltin("CSng", []*Type{AnyType}, []*Type{SingleType})
	a.addBuiltin("CDbl", []*Type{AnyType}, []*Type{DoubleType})
	a.addBuiltin("CStr", []*Type{AnyType}, []*Type{StringType})
	a.addBuiltin("CBool", []*Type{AnyType}, []*Type{BooleanType})

	// More classic string and time functions
	a.addBuiltin("StringOf", []*Type{IntegerType, AnyType}, []*Type{StringType}) // STRING$(n, c)
	a.addBuiltin("InstrFrom", []*Type{IntegerType, StringType, StringType}, []*Type{IntegerType})
	a.addBuiltin("Time", []*Type{}, []*Type{StringType})
	a.addBuiltin("Tab", []*Type{IntegerType}, []*Type{StringType})
	a.addBuiltin("Spc", []*Type{IntegerType}, []*Type{StringType})

	// The screen
	a.addBuiltin("Cls", []*Type{}, []*Type{})
	a.addBuiltin("Beep", []*Type{}, []*Type{})
	a.addBuiltin("Locate", []*Type{IntegerType, IntegerType}, []*Type{})
	a.addBuiltin("Color", []*Type{IntegerType, IntegerType}, []*Type{})

	// Numbered files (OPEN ... AS #n)
	a.addBuiltin("EOF", []*Type{IntegerType}, []*Type{BooleanType})
	a.addBuiltin("FreeFile", []*Type{}, []*Type{IntegerType})

	// These three are written out in place by the code generator.
	a.addBuiltin("UBound", []*Type{AnyType}, []*Type{IntegerType})
	a.addBuiltin("LBound", []*Type{AnyType}, []*Type{IntegerType})
	a.addBuiltin("Erase", []*Type{AnyType}, []*Type{})
	// IIf(condition, a, b) picks a or b. Its result has the type of a.
	a.addBuiltin("IIf", []*Type{BooleanType, AnyType, AnyType}, []*Type{AnyType})

	a.registerClassicBuiltins()
}

// builtinNames is every name registered by registerBuiltins, in the order
// they were added. It exists so a test can walk the list and check the code
// generator can actually emit each one -- the two lists used to drift, and
// a program could pass `dbasic check` and then fail `go build` with
// "Randomize is not defined".
//
// The list belongs to the package, not to one Analyzer, and analyzers are
// made on several goroutines at once (parallel tests, the language server),
// so it is kept behind a lock.
var (
	builtinMu    sync.Mutex
	builtinNames []string
	builtinSeen  = map[string]bool{}
)

func recordBuiltinName(name string) {
	builtinMu.Lock()
	defer builtinMu.Unlock()
	if builtinSeen[name] {
		return
	}
	builtinSeen[name] = true
	builtinNames = append(builtinNames, name)
}

// BuiltinNames returns the names of all built-in functions the analyzer
// accepts.
func BuiltinNames() []string {
	builtinMu.Lock()
	defer builtinMu.Unlock()
	out := make([]string, len(builtinNames))
	copy(out, builtinNames)
	return out
}

func (a *Analyzer) addBuiltin(name string, params []*Type, returns []*Type) {
	recordBuiltinName(name)
	var symType *Type
	if len(returns) > 0 {
		symType = NewFunctionType(params, returns)
	} else {
		symType = NewSubType(params)
	}

	sym := &Symbol{
		Name:    name,
		Kind:    SymFunction,
		Type:    symType,
		Builtin: true,
	}
	a.symbols.DefineGlobal(sym)
}

func (a *Analyzer) addVariadicBuiltin(name string, params []*Type, returns []*Type) {
	recordBuiltinName(name)
	var symType *Type
	if len(returns) > 0 {
		symType = NewVariadicFunctionType(params, returns)
	} else {
		symType = NewVariadicSubType(params)
	}

	sym := &Symbol{
		Name:    name,
		Kind:    SymFunction,
		Type:    symType,
		Builtin: true,
	}
	a.symbols.DefineGlobal(sym)
}

// SetSource sets the source code for error context
func (a *Analyzer) SetSource(source string) {
	a.lines = strings.Split(source, "\n")
}

// getSourceLine returns the source line at the given line number (1-indexed)
func (a *Analyzer) getSourceLine(lineNum int) string {
	if lineNum < 1 || lineNum > len(a.lines) {
		return ""
	}
	return a.lines[lineNum-1]
}

// Analyze performs semantic analysis on the program
func (a *Analyzer) Analyze(program *parser.Program) (*SymbolTable, []string) {
	// A caller that ignored the parser's errors hands us nil. Report that
	// rather than crashing: a nil program means parsing already failed, and
	// a panic here buries the real error under a stack trace.
	if program == nil {
		return a.symbols, []string{"nothing to analyse: the source did not parse"}
	}
	a.program = program

	// A program that did not parse cleanly has holes in its tree: a SUB
	// with no name yet, an expression that stops half-way. The parser has
	// already said what is wrong; the analyzer's job on such a tree is to
	// report what else it can and skip what it cannot make sense of. So each
	// statement is analysed on its own, and one that cannot be is left out.
	each := func(fn func(stmt parser.Statement)) {
		for _, stmt := range program.Statements {
			a.guarded(func() { fn(stmt) })
		}
	}

	// First pass: collect all imports (must be before type declarations)
	for _, stmt := range program.Statements {
		if is, ok := stmt.(*parser.ImportStatement); ok && is != nil {
			if !ValidImportPath(is.Package) {
				a.errorWithHint(is.Token.Line, "IMPORT %q is not a valid Go package path",
					"a package path looks like \"strings\" or \"github.com/someone/package\"", is.Package)
				continue
			}
			if is.Version != "" && !ValidModuleVersion(is.Version) {
				a.errorWithHint(is.Token.Line, "IMPORT %q: %q is not a valid module version",
					"a version looks like v1.2.3, as in IMPORT \"github.com/someone/package@v1.2.3\"", is.Package, is.Version)
				continue
			}
			a.symbols.AddImport(is.Package, is.Alias)
			if is.Alias == "." {
				a.dotImport = true
			}
		}
	}

	// Second pass: collect all type definitions.
	// Split into two sub-passes so that types can reference each other
	// (mutual recursion) and themselves (e.g. linked-list / tree nodes
	// with `Children AS []POINTER TO Node`). Sub-pass A registers a
	// name placeholder for every type; sub-pass B resolves fields.
	each(func(stmt parser.Statement) {
		switch ts := stmt.(type) {
		case *parser.TypeStatement:
			a.predeclareType(ts)
		case *parser.InterfaceStatement:
			a.declareInterface(ts)
		case *parser.EnumStatement:
			a.declareEnum(ts)
		}
	})
	each(func(stmt parser.Statement) {
		if ts, ok := stmt.(*parser.TypeStatement); ok {
			a.declareType(ts)
		}
	})
	a.guarded(func() { a.declareAliases(program) })

	// Third pass: collect all function/sub/method declarations
	each(func(stmt parser.Statement) {
		switch s := stmt.(type) {
		case *parser.SubStatement:
			a.withTypeParams(s.TypeParams, func() {
				a.declareSubOrFunction(s.Name.Value, s.Params, nil, s)
			})
		case *parser.FunctionStatement:
			a.withTypeParams(s.TypeParams, func() {
				a.declareSubOrFunction(s.Name.Value, s.Params, s.ReturnTypes, s)
			})
		case *parser.MethodStatement:
			a.declareMethod(s)
		case *parser.InterfaceStatement:
			a.declareInterfaceMethods(s)
		}
	})

	// Fourth pass: declare global DIM statements (so they're available in all functions)
	each(func(stmt parser.Statement) {
		// A classic program's top-level variables sit inside the Main the
		// parser built for it, flagged as belonging to the whole program.
		if sub, ok := stmt.(*parser.SubStatement); ok && sub.Implicit {
			a.declareGlobalDims(sub.Body)
			return
		}
		if ds, ok := stmt.(*parser.DimStatement); ok {
			var varType *Type
			if ds.Type == nil {
				saved := len(a.errors)
				varType = a.analyzeExpression(ds.Value)
				a.errors = a.errors[:saved]
				if spec := valueTypeSpec(ds.Value, varType); spec != nil {
					spec.Token = ds.Token
					ds.Type = spec
				}
			} else {
				varType = a.dimType(ds)
			}
			sym := &Symbol{
				Name: ds.Name.Value,
				Kind: SymVariable,
				Type: varType,
			}
			if err := a.symbols.DefineGlobal(sym); err != nil {
				// Allow rebind only when the type hasn't changed.
				existing := a.resolveName(ds.Name.Value)
				if existing == nil || existing.Type == nil ||
					existing.Type.Kind != varType.Kind {
					a.error(ds.Token.Line, "duplicate definition: %s (cannot rebind with different type)", ds.Name.Value)
				}
			}
		}
	})

	// OPTION IMPLICIT: the first use of a name declares it.
	a.guarded(func() {
		if a.implicit = a.optionImplicit(program); a.implicit {
			a.declareSharedImplicits(program)
		}
	})

	// Fifth pass: analyze all statements
	each(a.analyzeStatement)

	return a.symbols, a.errors
}

// guarded runs one step of the analysis so that a hole in the tree cannot
// take the whole analysis down with it. If the step trips over one, the
// analyzer is put back as it was before the step and carries on.
func (a *Analyzer) guarded(step func()) {
	scope := a.symbols.CurrentScope
	rets, inBody, loops, typeParams := a.currentReturnTypes, a.inFunctionBody, a.loopDepth, a.typeParams
	defer func() {
		if recover() != nil {
			a.loopLabels, a.pendingLabel = nil, ""
			a.symbols.CurrentScope = scope
			a.currentReturnTypes, a.inFunctionBody, a.loopDepth, a.typeParams = rets, inBody, loops, typeParams
		}
	}()
	step()
}

// TypeRegistry returns the type registry
func (a *Analyzer) TypeRegistry() *TypeRegistry {
	return a.types
}

// Errors returns the list of errors
func (a *Analyzer) Errors() []string {
	return a.errors
}

// SymbolTable returns the symbol table
func (a *Analyzer) SymbolTable() *SymbolTable {
	return a.symbols
}

func (a *Analyzer) error(line int, format string, args ...interface{}) {
	a.errorWithHint(line, format, "", args...)
}

func (a *Analyzer) errorWithHint(line int, format string, hint string, args ...interface{}) {
	var sb strings.Builder
	msg := fmt.Sprintf(format, args...)

	if line > 0 {
		sb.WriteString(fmt.Sprintf("semantic error at line %d: %s\n", line, msg))

		// Show source line with context
		sourceLine, _ := lexer.Excerpt(a.getSourceLine(line), 0)
		if sourceLine != "" {
			sb.WriteString(fmt.Sprintf("  %d | %s\n", line, sourceLine))
		}
	} else {
		sb.WriteString(fmt.Sprintf("semantic error: %s\n", msg))
	}

	if hint != "" {
		sb.WriteString(fmt.Sprintf("  hint: %s\n", hint))
	}

	a.errors = append(a.errors, sb.String())
}

// predeclareType registers a type's name with an empty struct so that
// later types (and the type itself, in recursive cases) can reference
// it. Fields are populated in declareType once every name is in scope.
func (a *Analyzer) predeclareType(stmt *parser.TypeStatement) {
	structType := NewStructType(stmt.Name.Value, nil)
	structType.Implements = stmt.Implements
	structType.Generic = len(stmt.TypeParams) > 0
	a.types.Register(stmt.Name.Value, structType)
}

func (a *Analyzer) declareType(stmt *parser.TypeStatement) {
	// TYPE Celsius AS DOUBLE: the new type behaves as the one it is made
	// from, under its own name. For a number that name is also its Go type,
	// which is what makes the code generator convert between a Celsius and
	// a plain DOUBLE where they meet.
	if stmt.Alias {
		return // TYPE A = B: see declareAliases
	}
	if stmt.Underlying != nil {
		under := a.resolveTypeSpec(stmt.Underlying)
		existing := a.types.Lookup(stmt.Name.Value)
		if existing == nil || under == nil || under == existing {
			return
		}
		named := *under
		named.Name = stmt.Name.Value
		named.Fields = nil
		if under.IsNumeric() {
			named.GoName = stmt.Name.Value
		}
		*existing = named
		return
	}

	prevTP := a.typeParams
	defer func() { a.typeParams = prevTP }()
	a.withTypeParams(stmt.TypeParams, func() {})
	a.typeParams = map[string]string{}
	for _, tp := range stmt.TypeParams {
		a.typeParams[strings.ToUpper(tp.Name.Value)] = tp.Name.Value
	}

	var fields []*StructField
	for _, f := range stmt.Fields {
		fieldType := a.resolveTypeSpec(f.Type)
		fields = append(fields, &StructField{
			Name: f.Name.Value,
			Type: fieldType,
		})
	}

	// Mutate the placeholder registered in predeclareType so that any
	// pointer types already constructed against the empty placeholder
	// see the populated field list.
	var embedded []string
	for _, e := range stmt.Embedded {
		embedded = append(embedded, e.TypeName)
	}
	if existing := a.types.Lookup(stmt.Name.Value); existing != nil {
		existing.Fields = fields
		existing.Implements = stmt.Implements
		existing.Embedded = embedded
		return
	}
	structType := NewStructType(stmt.Name.Value, fields)
	structType.Implements = stmt.Implements
	a.types.Register(stmt.Name.Value, structType)
}

// receiverTypeParams puts in scope the type parameters a method's receiver
// names -- the T of `(s AS POINTER TO Stack OF T)`. A receiver's type
// arguments are parameters, not types that already exist.
func (a *Analyzer) receiverTypeParams(recv *parser.TypeSpec) (restore func()) {
	prev := a.typeParams
	if recv != nil && recv.IsPointer && recv.ElementType != nil {
		recv = recv.ElementType
	}
	a.typeParams = map[string]string{}
	if recv != nil {
		for _, ta := range recv.TypeArgs {
			if ta != nil && ta.Token.Literal != "" {
				a.typeParams[strings.ToUpper(ta.Token.Literal)] = ta.Token.Literal
			}
		}
	}
	return func() { a.typeParams = prev }
}

func (a *Analyzer) declareMethod(stmt *parser.MethodStatement) {
	defer a.receiverTypeParams(stmt.ReceiverType)()
	// Get the receiver type name
	var receiverTypeName string
	if stmt.ReceiverType.IsPointer {
		receiverTypeName = stmt.ReceiverType.ElementType.Name
	} else {
		receiverTypeName = stmt.ReceiverType.Name
	}

	// A method written on an alias belongs to the type the alias names.
	if t := a.types.Lookup(receiverTypeName); t != nil && t.AliasOf != nil {
		receiverTypeName = t.root().Name
	}

	// Method name is TypeName.MethodName for symbol table
	methodName := receiverTypeName + "." + stmt.Name.Value

	var paramTypes []*Type
	for _, p := range stmt.Params {
		paramTypes = append(paramTypes, a.resolveTypeSpec(p.Type))
	}

	var retTypes []*Type
	for _, rt := range stmt.ReturnTypes {
		retTypes = append(retTypes, a.resolveTypeSpec(rt))
	}

	symType := NewFunctionType(paramTypes, retTypes)

	// An `Error() AS STRING` method makes the type usable as an ERROR.
	if strings.EqualFold(stmt.Name.Value, "Error") && len(paramTypes) == 0 &&
		len(retTypes) == 1 && retTypes[0] != nil && retTypes[0].Kind == TypeString {
		if t := a.types.Lookup(receiverTypeName); t != nil {
			t.IsError = true
		}
	}

	sym := &Symbol{
		Name: methodName,
		Kind: SymFunction,
		Type: symType,
		Node: stmt,
	}

	if err := a.symbols.DefineGlobal(sym); err != nil {
		a.error(stmt.Token.Line, "duplicate method definition: %s", methodName)
	}
}

func (a *Analyzer) declareSubOrFunction(name string, params []*parser.Parameter, returnTypes []*parser.TypeSpec, node parser.Node) {
	var paramTypes []*Type
	variadic := false
	for _, p := range params {
		if p.Variadic {
			// The fixed parameters are checked; what follows is open-ended.
			a.resolveTypeSpec(p.Type)
			variadic = true
			break
		}
		paramTypes = append(paramTypes, a.resolveTypeSpec(p.Type))
	}

	var retTypes []*Type
	for _, rt := range returnTypes {
		retTypes = append(retTypes, a.resolveTypeSpec(rt))
	}

	var symType *Type
	var symKind SymbolKind

	if len(returnTypes) > 0 {
		symType = NewFunctionType(paramTypes, retTypes)
		symKind = SymFunction
	} else {
		symType = NewSubType(paramTypes)
		symKind = SymSub
	}
	symType.Variadic = variadic

	sym := &Symbol{
		Name: name,
		Kind: symKind,
		Type: symType,
		Node: node,
	}

	if err := a.symbols.DefineGlobal(sym); err != nil {
		a.error(0, "duplicate definition: %s", name)
	}
}

func (a *Analyzer) resolveTypeSpec(spec *parser.TypeSpec) *Type {
	if spec == nil {
		return VoidType
	}

	if spec.IsFunc {
		var params, rets []*Type
		variadic := false
		for _, p := range spec.FuncParams {
			if p.Variadic {
				a.resolveTypeSpec(&parser.TypeSpec{Token: p.Token, Name: p.Name, IsPointer: p.IsPointer,
					IsChannel: p.IsChannel, ElementType: p.ElementType, IsArray: p.IsArray, IsMap: p.IsMap, KeyType: p.KeyType})
				variadic = true
				break
			}
			params = append(params, a.resolveTypeSpec(p))
		}
		for _, r := range spec.FuncReturns {
			rets = append(rets, a.resolveTypeSpec(r))
		}
		var t *Type
		if len(rets) > 0 {
			t = NewFunctionType(params, rets)
		} else {
			t = NewSubType(params)
		}
		t.Variadic = variadic
		return t
	}

	if spec.IsPointer {
		elemType := a.resolveTypeSpec(spec.ElementType)
		return NewPointerType(elemType)
	}

	// INTEGER OR DOUBLE: a type set, which only Go can check.
	if len(spec.Union) > 0 {
		for _, alt := range spec.Union {
			a.resolveTypeSpec(alt)
		}
		return AnyType
	}

	// TYPE{X AS INTEGER, Y AS STRING}: a struct with no name.
	if spec.IsStruct {
		var fields []*StructField
		for _, f := range spec.StructFields {
			fields = append(fields, &StructField{Name: f.Name.Value, Type: a.resolveTypeSpec(f.Type)})
		}
		return &Type{Kind: TypeStruct, Fields: fields}
	}

	if spec.IsChannel {
		elemType := a.resolveTypeSpec(spec.ElementType)
		return NewChannelType(elemType)
	}

	if spec.IsMap {
		keyType := a.resolveTypeSpec(spec.KeyType)
		valueType := a.resolveTypeSpec(spec.ElementType)
		return NewMapType(keyType, valueType)
	}

	// Handle slice/array types with []TYPE syntax
	if spec.IsArray {
		var elemType *Type
		if spec.ElementType != nil {
			// New syntax: []TYPE - element type is in ElementType
			elemType = a.resolveTypeSpec(spec.ElementType)
		} else {
			// Legacy: TYPE() syntax - element type comes from Name
			elemType = TypeFromName(spec.Name)
			if elemType == nil {
				elemType = a.types.Lookup(spec.Name)
			}
			if elemType == nil {
				a.error(spec.Token.Line, "unknown type: %s", spec.Name)
				return AnyType
			}
		}
		t := NewSliceType(elemType)
		if spec.BasicArray {
			a.recordArrayBounds(spec, t)
		}
		return t
	}

	// Check for external Go type (package.Type syntax)
	if strings.Contains(spec.Name, ".") {
		parts := strings.SplitN(spec.Name, ".", 2)
		alias := parts[0]
		typeName := parts[1]

		// Verify the import exists
		importInfo := a.symbols.GetImport(alias)
		if importInfo == nil {
			a.error(spec.Token.Line, "unknown package: %s", alias)
			return AnyType
		}

		return NewExternalType(alias, typeName, importInfo.Path)
	}

	// A type parameter of the generic routine we are inside: any type.
	if declared, ok := a.typeParams[strings.ToUpper(spec.Name)]; ok {
		spec.Name = declared
		return &Type{Kind: TypeAny, Name: declared}
	}

	// STRING * 20: always exactly that many characters.
	if spec.FixedLen != nil {
		n, ok := a.constInt(spec.FixedLen)
		if !ok || n < 1 {
			a.errorOnce(spec.Token.Line, "the length of a fixed-length string must be a whole number of 1 or more, known when compiling",
				"write STRING * 20, or STRING * NameLen where NameLen is a CONST")
			return StringType
		}
		spec.FixedLenValue = n
		return &Type{Kind: TypeString, Name: "STRING", FixedLen: n}
	}

	// A program's own type wins over a built-in of the same name, except
	// for the classic core types, which cannot be redefined.
	baseType := TypeFromName(spec.Name)
	if baseType == nil || !IsCoreTypeName(spec.Name) {
		if user := a.types.Lookup(spec.Name); user != nil {
			baseType = user
		}
	}
	if baseType == nil {
		// With a dot import in the program the name may be a type of that
		// package; it is written into the Go as it stands.
		if a.dotImport && spec.Token.Literal != "" && strings.EqualFold(spec.Token.Literal, spec.Name) {
			spec.Name = spec.Token.Literal
			return &Type{Kind: TypeExternal, Name: spec.Name}
		}
		a.error(spec.Token.Line, "unknown type: %s", spec.Name)
		return AnyType
	}

	return baseType
}

func (a *Analyzer) analyzeStatement(stmt parser.Statement) {
	switch s := stmt.(type) {
	case *parser.ImportStatement:
		// Already handled in first pass
	case *parser.DimStatement:
		a.analyzeDimStatement(s)
	case *parser.ReDimStatement:
		a.analyzeReDimStatement(s)
	case *parser.ResumeStatement:
		// Its label is checked for the routine as a whole (checkLabels).
	case *parser.RecordIOStatement:
		a.analyzeRecordIO(s)
	case *parser.FieldStatement:
		a.analyzeFieldStatement(s)
	case *parser.LetStatement:
		a.analyzeLetStatement(s)
	case *parser.ConstStatement:
		a.analyzeConstStatement(s)
	case *parser.AssignmentStatement:
		a.analyzeAssignmentStatement(s)
	case *parser.MultiAssignmentStatement:
		a.analyzeMultiAssignmentStatement(s)
	case *parser.PrintStatement:
		a.analyzePrintStatement(s)
	case *parser.InputStatement:
		a.analyzeInputStatement(s)
	case *parser.IfStatement:
		a.analyzeIfStatement(s)
	case *parser.ForStatement:
		a.inLabelledLoop(func() { a.analyzeForStatement(s) })
	case *parser.WhileStatement:
		a.inLabelledLoop(func() { a.analyzeWhileStatement(s) })
	case *parser.DoLoopStatement:
		a.inLabelledLoop(func() { a.analyzeDoLoopStatement(s) })
	case *parser.SelectStatement:
		a.analyzeSelectStatement(s)
	case *parser.TypeStatement:
		// Already handled in first pass
	case *parser.SubStatement:
		a.analyzeSubStatement(s)
	case *parser.FunctionStatement:
		a.analyzeFunctionStatement(s)
	case *parser.MethodStatement:
		a.analyzeMethodStatement(s)
	case *parser.ReturnStatement:
		a.analyzeReturnStatement(s)
	case *parser.ExitStatement:
		// Valid exit types are checked by parser
		if s.Label != "" {
			s.Label = a.checkLoopLabel(s.Token.Line, "EXIT "+s.ExitType, s.Label)
		}
	case *parser.ContinueStatement:
		if a.loopDepth == 0 {
			a.error(s.Token.Line, "CONTINUE is only allowed inside a FOR, WHILE or DO loop")
		} else if s.Label != "" {
			s.Label = a.checkLoopLabel(s.Token.Line, "CONTINUE", s.Label)
		}
	case *parser.FallthroughStatement:
		if !a.fallthroughOK[s] {
			a.errorWithHint(s.Token.Line, "FALLTHROUGH must be the last statement of a CASE that has another CASE after it",
				"it carries on into the statements of the next CASE of a SELECT CASE")
		}
	case *parser.GotoStatement:
		// Label resolution is done later
	case *parser.LabelStatement:
		a.analyzeLabelStatement(s)
	case *parser.OnErrStatement:
		a.analyzeOnErrStatement(s)
	case *parser.SpawnStatement:
		a.analyzeSpawnStatement(s)
	case *parser.DeferStatement:
		a.analyzeDeferStatement(s)
	case *parser.SendStatement:
		a.analyzeSendStatement(s)
	case *parser.ReceiveStatement:
		a.analyzeReceiveStatement(s)
	case *parser.ExpressionStatement:
		if s.Expression != nil {
			a.analyzeExpression(s.Expression)
		}
	case *parser.WithStatement:
		a.analyzeExpression(s.Receiver)
		a.analyzeBlockStatement(s.Body)
	case *parser.LineInputStatement:
		if s.File != nil {
			a.analyzeExpression(s.File)
		}
		if s.Prompt != nil {
			a.analyzeExpression(s.Prompt)
		}
		if s.Target != nil {
			if t := a.analyzeExpression(s.Target); t.Kind != TypeString && t.Kind != TypeAny {
				a.error(s.Token.Line, "LINE INPUT reads into a STRING, not %s", t.String())
			}
		}
	case *parser.ForEachStatement:
		a.inLabelledLoop(func() { a.analyzeForEachStatement(s) })
	case *parser.ChanSelectStatement:
		a.analyzeChanSelectStatement(s)
	case *parser.TypeSwitchStatement:
		a.analyzeTypeSwitchStatement(s)
	case *parser.GosubStatement, *parser.RestoreStatement:
		// Labels are checked for the routine as a whole (checkLabels).
	case *parser.OnGotoStatement:
		if t := a.analyzeExpression(s.Selector); !t.IsNumeric() && t.Kind != TypeAny {
			if s.Event != "" {
				a.error(s.Token.Line, "ON %s(n) needs a number, got %s", s.Event, t.String())
			} else {
				a.error(s.Token.Line, "ON ... GOTO/GOSUB needs a number to choose by, got %s", t.String())
			}
		}
		if s.Event != "" {
			a.checkEvent(s.Token.Line, s.Event, s.Selector)
		}
	case *parser.CgoStatement:
		a.analyzeCgo(s)
	case *parser.EventSwitchStatement:
		if s.Key != nil {
			if t := a.analyzeExpression(s.Key); !t.IsNumeric() && t.Kind != TypeAny {
				a.error(s.Token.Line, "KEY(n) needs a number, got %s", t.String())
			}
			a.checkEvent(s.Token.Line, s.Event, s.Key)
		}
	case *parser.DataStatement:
		for _, v := range s.Values {
			a.analyzeExpression(v)
		}
	case *parser.ReadStatement:
		a.analyzeReadStatement(s)
	case *parser.OpenStatement:
		if t := a.analyzeExpression(s.Path); t.Kind != TypeString && t.Kind != TypeAny {
			a.error(s.Token.Line, "OPEN needs the file name as a STRING, got %s", t.String())
		}
		a.analyzeExpression(s.FileNum)
		if s.ModeExpr != nil {
			if t := a.analyzeExpression(s.ModeExpr); t.Kind != TypeString && t.Kind != TypeAny {
				a.errorWithHint(s.Token.Line, "OPEN needs FOR and a mode after the file name",
					"use: OPEN name FOR INPUT AS #1  (or the old form OPEN \"I\", #1, name)")
			}
		}
		if s.RecLen != nil {
			if t := a.analyzeExpression(s.RecLen); !t.IsNumeric() && t.Kind != TypeAny {
				a.error(s.Token.Line, "the record length of OPEN must be a number, got %s", t.String())
			}
		}
	case *parser.CloseStatement:
		for _, n := range s.FileNums {
			a.analyzeExpression(n)
		}
	case *parser.InterfaceStatement:
		for _, set := range s.TypeSets {
			a.resolveTypeSpec(set)
		}
		a.withTypeParams(nil, func() {
			for _, m := range s.Methods {
				for _, prm := range m.Params {
					a.resolveTypeSpec(prm.Type)
				}
				for _, rt := range m.ReturnTypes {
					a.resolveTypeSpec(rt)
				}
			}
		})
	case *parser.EnumStatement:
		for _, m := range s.Members {
			if m.Value != nil {
				if t := a.analyzeExpression(m.Value); !t.IsInteger() && t.Kind != TypeAny {
					a.error(m.Token.Line, "ENUM values are whole numbers, got %s", t.String())
				}
			}
		}
	case *parser.BlockStatement:
		a.analyzeBlockStatement(s)
	}
}

// withTypeParams runs body with the given generic type parameters in scope.
func (a *Analyzer) withTypeParams(params []*parser.TypeParam, body func()) {
	prev := a.typeParams
	a.typeParams = map[string]string{}
	for _, tp := range params {
		if tp.Constraint != nil && !strings.Contains(tp.Constraint.Name, ".") &&
			!strings.EqualFold(tp.Constraint.Name, "ANY") && !strings.EqualFold(tp.Constraint.Name, "COMPARABLE") {
			a.resolveTypeSpec(tp.Constraint)
		}
		a.typeParams[strings.ToUpper(tp.Name.Value)] = tp.Name.Value
	}
	body()
	a.typeParams = prev
}

func (a *Analyzer) analyzeDimStatement(stmt *parser.DimStatement) {
	if len(stmt.Embed) > 0 && stmt.Type != nil {
		a.analyzeEmbedded(stmt)
	}
	for _, d := range stmt.Dims {
		if t := a.analyzeExpression(d); !t.IsNumeric() && t.Kind != TypeAny {
			a.error(stmt.Token.Line, "the size of %s must be a number, got %s", stmt.Name.Value, t.String())
		}
	}
	if len(stmt.Dims) == 0 && stmt.ArraySize != nil {
		a.analyzeExpression(stmt.ArraySize)
	}
	for _, lo := range stmt.Lowers {
		if lo != nil {
			a.analyzeExpression(lo)
		}
	}

	// `DIM x = value` takes its type from the value.
	var varType, valueType *Type
	if stmt.Type == nil {
		valueType = a.analyzeExpression(stmt.Value)
		varType = valueType
		if varType == nil || varType.Kind == TypeVoid {
			a.error(stmt.Token.Line, "cannot tell the type of %s from its starting value", stmt.Name.Value)
			varType = AnyType
		}
		if spec := valueTypeSpec(stmt.Value, varType); spec != nil {
			spec.Token = stmt.Token
			stmt.Type = spec
		}
	} else {
		// `DIM xs(N) AS T` declares a list of T (one list per bound).
		varType = a.dimType(stmt)
	}

	// Program-wide variables were defined in the earlier pass. Otherwise:
	// try to define locally. If a same-name variable already exists in this
	// scope, allow the rebind silently when the type matches (BASIC-friendly);
	// only error if the type changed.
	alreadyGlobal := stmt.Global || (a.symbols.IsGlobalScope() && a.resolveName(stmt.Name.Value) != nil)
	if !alreadyGlobal {
		sym := &Symbol{
			Name: stmt.Name.Value,
			Kind: SymVariable,
			Type: varType,
			Node: stmt,
		}

		if err := a.symbols.Define(sym); err != nil {
			existing := a.symbols.CurrentScope.ResolveLocal(stmt.Name.Value)
			// A counter that an earlier FOR created is a number already; a
			// DIM of it as another kind of number changes nothing.
			fromLoop := false
			if existing != nil && existing.Type != nil {
				_, isLoop := existing.Node.(*parser.ForStatement)
				fromLoop = isLoop && existing.Type.IsNumeric() && varType.IsNumeric()
			}
			if !fromLoop && (existing == nil || existing.Type == nil ||
				existing.Type.Kind != varType.Kind) {
				a.error(stmt.Token.Line, "%s (cannot rebind with different type)", err.Error())
			}
		}
	}

	if stmt.Value != nil && valueType == nil {
		valueType = a.analyzeExpression(stmt.Value)
		if !varType.IsCompatibleWith(valueType) {
			a.error(stmt.Token.Line, "type mismatch: cannot assign %s to %s",
				valueType.String(), varType.String())
		}
	}
}

func (a *Analyzer) analyzeLetStatement(stmt *parser.LetStatement) {
	// Infer type from the value expression
	valueType := a.analyzeExpression(stmt.Value)

	// OPTION IMPLICIT: LET is an assignment and nothing more, so a name it
	// is the first to mention is typed as any undeclared name is.
	if a.resolveName(stmt.Name.Value) == nil {
		a.implicitVariable(stmt.Name, 0)
	}

	// LET on a variable that already exists simply gives it a new value,
	// which is all LET ever did in classic BASIC.
	if existing := a.resolveName(stmt.Name.Value); existing != nil &&
		(existing.Kind == SymVariable || existing.Kind == SymParameter) {
		stmt.Reassign = true
		stmt.Name.Value = existing.Name
		if existing.Type != nil && !existing.Type.IsCompatibleWith(valueType) {
			a.error(stmt.Token.Line, "type mismatch in assignment: cannot assign %s to %s",
				valueType.String(), existing.Type.String())
		}
		return
	}

	sym := &Symbol{
		Name: stmt.Name.Value,
		Kind: SymVariable,
		Type: valueType,
		Node: stmt,
	}

	if err := a.symbols.Define(sym); err != nil {
		a.error(stmt.Token.Line, err.Error())
	}
}

func (a *Analyzer) analyzeConstStatement(stmt *parser.ConstStatement) {
	// CONST X = 5 takes its type from the value.
	var constType, valueType *Type
	if stmt.Type == nil {
		valueType = a.analyzeExpression(stmt.Value)
		constType = valueType
	} else {
		constType = a.resolveTypeSpec(stmt.Type)
	}

	sym := &Symbol{
		Name: stmt.Name.Value,
		Kind: SymConstant,
		Type: constType,
		Node: stmt,
	}

	if err := a.symbols.Define(sym); err != nil {
		a.error(stmt.Token.Line, err.Error())
	}

	if stmt.Value != nil && valueType == nil {
		valueType = a.analyzeExpression(stmt.Value)
		if !constType.IsCompatibleWith(valueType) {
			a.error(stmt.Token.Line, "type mismatch in constant declaration")
		}
	}
}

func (a *Analyzer) analyzeAssignmentStatement(stmt *parser.AssignmentStatement) {
	if a.analyzeMidAssignment(stmt) {
		return
	}
	leftType := a.analyzeExpression(stmt.Left)
	rightType := a.analyzeExpression(stmt.Value)

	if id, ok := stmt.Left.(*parser.Identifier); ok {
		if sym := a.resolveName(id.Value); sym != nil && sym.Kind == SymConstant {
			a.error(stmt.Token.Line, "%s is a constant and cannot be given a new value", id.Value)
		}
	}

	// x MOD= n, x <<= n, x >>= n work on whole numbers.
	switch stmt.Operator {
	case "%", "<<", ">>":
		whole := func(t *Type) bool { return t.IsInteger() || t.Kind == TypeAny || t.Kind == TypeExternal }
		if !whole(leftType) || !whole(rightType) {
			name := map[string]string{"%": "MOD=", "<<": "<<=", ">>": ">>="}[stmt.Operator]
			a.error(stmt.Token.Line, "%s works on whole numbers, not %s and %s", name, leftType.String(), rightType.String())
		}
		return
	}

	// s &= x  joins text; anything can be joined on.
	if stmt.Operator == "&" {
		if leftType.Kind != TypeString && leftType.Kind != TypeAny {
			a.error(stmt.Token.Line, "&= joins text onto a STRING, not %s", leftType.String())
		}
		return
	}

	if !leftType.IsCompatibleWith(rightType) {
		a.error(stmt.Token.Line, "type mismatch in assignment: cannot assign %s to %s",
			rightType.String(), leftType.String())
	}
}

func (a *Analyzer) analyzeMultiAssignmentStatement(stmt *parser.MultiAssignmentStatement) {
	// Tuple assignment: a, b = b, a
	if len(stmt.Values) > 0 {
		if len(stmt.Values) != len(stmt.Targets) {
			a.error(stmt.Token.Line, "%d variables on the left but %d values on the right",
				len(stmt.Targets), len(stmt.Values))
		}
		for i, target := range stmt.Targets {
			tt := a.analyzeExpression(target)
			if i < len(stmt.Values) {
				vt := a.analyzeExpression(stmt.Values[i])
				if !tt.IsCompatibleWith(vt) {
					a.error(stmt.Token.Line, "type mismatch in assignment at position %d: cannot assign %s to %s",
						i+1, vt.String(), tt.String())
				}
			}
		}
		return
	}

	// Map lookup that also says whether the key was there: v, ok = m[key]
	if idx, ok := stmt.Value.(*parser.IndexExpression); ok && !idx.IsSlice {
		if len(stmt.Targets) != 2 {
			a.error(stmt.Token.Line, "a map lookup gives two values (value, found)")
			return
		}
		a.analyzeExpression(stmt.Value)
		a.analyzeExpression(stmt.Targets[0])
		if okType := a.analyzeExpression(stmt.Targets[1]); !okType.IsCompatibleWith(BooleanType) {
			a.error(stmt.Token.Line, "the second variable of a map lookup must be BOOLEAN, got %s", okType.String())
		}
		return
	}
	// Check for type assertion with ok pattern: value, ok = expr.(Type)
	if typeAssert, ok := stmt.Value.(*parser.TypeAssertionExpression); ok {
		if len(stmt.Targets) != 2 {
			a.error(stmt.Token.Line, "type assertion with ok pattern requires exactly 2 targets (value, ok)")
			return
		}
		// Analyze the type assertion value
		a.analyzeExpression(typeAssert.Value)
		// Analyze both targets
		for _, target := range stmt.Targets {
			a.analyzeExpression(target)
		}
		return
	}

	// Comma-ok channel receive: value, ok = <-ch
	if recv, ok := stmt.Value.(*parser.ReceiveExpression); ok {
		if len(stmt.Targets) != 2 {
			a.error(stmt.Token.Line, "comma-ok receive requires exactly 2 targets (value, ok)")
			return
		}
		chanType := a.analyzeExpression(recv.Channel)
		if chanType.Kind == TypeAny || chanType.Kind == TypeExternal {
			// A channel handed back by Go code: nothing to check.
			a.analyzeExpression(stmt.Targets[0])
			a.analyzeExpression(stmt.Targets[1])
			return
		}
		if chanType.Kind != TypeChannel {
			a.error(stmt.Token.Line, "cannot receive from non-channel type")
			return
		}
		valType := a.analyzeExpression(stmt.Targets[0])
		if !valType.IsCompatibleWith(chanType.ElementType) {
			a.error(stmt.Token.Line, "cannot receive %s into %s",
				chanType.ElementType.String(), valType.String())
		}
		okType := a.analyzeExpression(stmt.Targets[1])
		if !okType.IsCompatibleWith(BooleanType) {
			a.error(stmt.Token.Line, "comma-ok receive flag must be BOOLEAN, got %s", okType.String())
		}
		return
	}

	// Get the types of the right-hand side (should be a function call)
	call, ok := stmt.Value.(*parser.CallExpression)
	if !ok {
		a.error(stmt.Token.Line, "multiple assignment requires function call or type assertion on right side")
		return
	}

	// Check if this is an external Go method call - skip validation
	if mem, isMember := call.Function.(*parser.MemberExpression); isMember && a.memberMethod(mem, len(call.Arguments)) == nil {
		// External Go function call - analyze arguments and targets but don't validate return count
		for _, arg := range call.Arguments {
			a.analyzeExpression(arg)
		}
		var lastType *Type
		for _, target := range stmt.Targets {
			lastType = a.analyzeExpression(target)
		}
		// External calls have no signature info; fall back to the
		// last target's pre-declared type. By Go convention an `err`
		// variable will already be `AS ERROR`.
		if lastType != nil && lastType.Kind == TypeError {
			stmt.LastTargetIsError = true
		}
		return
	}

	funcSym := a.resolveFunctionCall(call)
	if funcSym == nil || funcSym.Type == nil {
		return
	}

	if len(funcSym.Type.ReturnTypes) != len(stmt.Targets) {
		a.error(stmt.Token.Line, "wrong number of values in multiple assignment: expected %d, got %d",
			len(funcSym.Type.ReturnTypes), len(stmt.Targets))
		return
	}

	for i, target := range stmt.Targets {
		targetType := a.analyzeExpression(target)
		if !targetType.IsCompatibleWith(funcSym.Type.ReturnTypes[i]) {
			a.error(stmt.Token.Line, "type mismatch in multiple assignment at position %d", i+1)
		}
	}

	// Mark for ONERR codegen: if the last return is ERROR, codegen can
	// emit an automatic `if errVar != nil { ... }` after this assignment.
	if n := len(funcSym.Type.ReturnTypes); n > 0 && funcSym.Type.ReturnTypes[n-1].Kind == TypeError {
		stmt.LastTargetIsError = true
	}
}

func (a *Analyzer) analyzePrintStatement(stmt *parser.PrintStatement) {
	if stmt.File != nil {
		a.analyzeExpression(stmt.File)
	}
	if stmt.Using != nil {
		if t := a.analyzeExpression(stmt.Using); t.Kind != TypeString && t.Kind != TypeAny {
			a.error(stmt.Token.Line, "PRINT USING needs its format as a STRING, got %s", t.String())
		}
	}
	for _, val := range stmt.Values {
		a.analyzeExpression(val)
	}
}

func (a *Analyzer) analyzeInputStatement(stmt *parser.InputStatement) {
	if stmt.File != nil {
		a.analyzeExpression(stmt.File)
	}
	if stmt.Prompt != nil {
		a.analyzeExpression(stmt.Prompt)
	}
	targets := stmt.Targets
	if len(targets) == 0 && stmt.Variable != nil {
		targets = []parser.Expression{stmt.Variable}
	}
	for _, target := range targets {
		// Check that the variable exists, and is something typing can fill.
		if id, ok := target.(*parser.Identifier); ok && a.resolveName(id.Value) == nil && a.implicitVariable(id, 0) == nil {
			a.errorWithHint(stmt.Token.Line, "undefined variable: %s",
				"declare it first, for example: DIM "+id.Value+" AS STRING", id.Value)
			continue
		}
		t := a.analyzeExpression(target)
		switch t.Kind {
		case TypeInteger, TypeLong, TypeSingle, TypeDouble, TypeString, TypeBoolean, TypeAny:
		default:
			a.error(stmt.Token.Line, "INPUT can fill numbers and strings, not %s", t.String())
		}
	}
}

func (a *Analyzer) analyzeIfStatement(stmt *parser.IfStatement) {
	condType := a.analyzeExpression(stmt.Condition)
	if !isTruthy(condType) {
		a.error(stmt.Token.Line, "IF condition must be boolean or a number, got %s", condType.String())
	}

	a.analyzeBlockStatement(stmt.Consequence)

	for _, elseif := range stmt.ElseIfs {
		condType := a.analyzeExpression(elseif.Condition)
		if !isTruthy(condType) {
			a.error(elseif.Token.Line, "ELSEIF condition must be boolean or a number")
		}
		a.analyzeBlockStatement(elseif.Consequence)
	}

	if stmt.Alternative != nil {
		a.analyzeBlockStatement(stmt.Alternative)
	}
}

func (a *Analyzer) analyzeForStatement(stmt *parser.ForStatement) {
	startType := a.analyzeExpression(stmt.Start)
	endType := a.analyzeExpression(stmt.End)

	if (!startType.IsNumeric() && startType.Kind != TypeAny) || (!endType.IsNumeric() && endType.Kind != TypeAny) {
		a.error(stmt.Token.Line, "FOR loop bounds must be numeric")
	}

	fractional := startType.IsFloat() || endType.IsFloat()
	if stmt.Step != nil {
		stepType := a.analyzeExpression(stmt.Step)
		if !stepType.IsNumeric() && stepType.Kind != TypeAny {
			a.error(stmt.Token.Line, "FOR loop step must be numeric")
		}
		fractional = fractional || stepType.IsFloat()
	}

	// The loop counter. If the variable already exists the loop uses it as
	// it is; otherwise the loop creates it, counting in whole numbers unless
	// a bound or the step is fractional. A counter the loop creates belongs
	// to the block the FOR is written in, not to the loop: it is still there,
	// holding its last value, after NEXT.
	varType := IntegerType
	if a.resolveName(stmt.Variable.Value) == nil {
		a.implicitVariable(stmt.Variable, 0) // OPTION IMPLICIT: an ordinary undeclared variable
	}
	if existing := a.resolveName(stmt.Variable.Value); existing != nil &&
		(existing.Kind == SymVariable || existing.Kind == SymParameter) && existing.Type != nil {
		stmt.Variable.Value = existing.Name
		varType = existing.Type
		if !varType.IsNumeric() && varType.Kind != TypeAny {
			a.error(stmt.Token.Line, "FOR needs a numeric counter, but %s is %s", existing.Name, varType.String())
		}
	} else {
		if fractional {
			varType = DoubleType
			stmt.IsFloat = true
		}
		a.symbols.Define(&Symbol{
			Name: stmt.Variable.Value,
			Kind: SymVariable,
			Type: varType,
			Node: stmt,
		})
	}

	a.symbols.EnterScope("for")
	defer a.symbols.ExitScope()

	a.loopDepth++
	a.analyzeBlockStatement(stmt.Body)
	a.loopDepth--
}

func (a *Analyzer) analyzeWhileStatement(stmt *parser.WhileStatement) {
	condType := a.analyzeExpression(stmt.Condition)
	if !isTruthy(condType) {
		a.error(stmt.Token.Line, "WHILE condition must be boolean or a number")
	}

	a.symbols.EnterScope("while")
	a.loopDepth++
	a.analyzeBlockStatement(stmt.Body)
	a.loopDepth--
	a.symbols.ExitScope()
}

func (a *Analyzer) analyzeDoLoopStatement(stmt *parser.DoLoopStatement) {
	if stmt.Condition != nil {
		if stmt.IsPreCondition {
			condType := a.analyzeExpression(stmt.Condition)
			if !isTruthy(condType) {
				a.error(stmt.Token.Line, "DO/LOOP condition must be boolean or a number")
			}
		}
	}

	a.symbols.EnterScope("do")
	a.loopDepth++
	a.analyzeBlockStatement(stmt.Body)
	a.loopDepth--
	// A LOOP WHILE / LOOP UNTIL condition is tested at the bottom of the
	// loop, where it can see what the body declared.
	if stmt.Condition != nil && !stmt.IsPreCondition {
		condType := a.analyzeExpression(stmt.Condition)
		if !isTruthy(condType) {
			a.error(stmt.Token.Line, "DO/LOOP condition must be boolean or a number")
		}
	}
	a.symbols.ExitScope()
}

func (a *Analyzer) analyzeSelectStatement(stmt *parser.SelectStatement) {
	testType := a.analyzeExpression(stmt.TestExpr)

	// A FALLTHROUGH is in order as the last statement of any CASE but the
	// final clause (CASE ELSE, when there is one, comes last in the Go).
	for i, c := range stmt.Cases {
		if c.Body == nil || len(c.Body.Statements) == 0 || (i == len(stmt.Cases)-1 && stmt.Default == nil) {
			continue
		}
		if ft, ok := c.Body.Statements[len(c.Body.Statements)-1].(*parser.FallthroughStatement); ok {
			if a.fallthroughOK == nil {
				a.fallthroughOK = map[*parser.FallthroughStatement]bool{}
			}
			a.fallthroughOK[ft] = true
		}
	}

	for _, caseClause := range stmt.Cases {
		check := func(val parser.Expression) {
			caseType := a.analyzeExpression(val)
			if !testType.IsCompatibleWith(caseType) {
				a.error(caseClause.Token.Line, "case value type mismatch")
			}
		}
		for _, val := range caseClause.Values {
			check(val)
		}
		for _, r := range caseClause.Ranges {
			check(r.Low)
			check(r.High)
		}
		for _, c := range caseClause.Compares {
			check(c.Value)
		}
		a.analyzeBlockStatement(caseClause.Body)
	}

	if stmt.Default != nil {
		a.analyzeBlockStatement(stmt.Default)
	}
}

// paramType is the type a parameter has inside its routine. A variadic
// parameter (`nums AS ...INTEGER`) arrives as a list.
func (a *Analyzer) paramType(param *parser.Parameter) *Type {
	t := a.resolveTypeSpec(param.Type)
	if param.Variadic {
		return NewSliceType(t)
	}
	return t
}

func (a *Analyzer) analyzeSubStatement(stmt *parser.SubStatement) {
	prevTP := a.typeParams
	a.withTypeParams(stmt.TypeParams, func() {})
	a.typeParams = map[string]string{}
	for _, tp := range stmt.TypeParams {
		a.typeParams[strings.ToUpper(tp.Name.Value)] = tp.Name.Value
	}
	defer func() { a.typeParams = prevTP }()

	a.checkLabels(stmt.Body)
	a.symbols.EnterScope(stmt.Name.Value)
	defer a.symbols.ExitScope()

	// Define parameters
	for _, param := range stmt.Params {
		paramType := a.paramType(param)
		sym := &Symbol{
			Name:    param.Name.Value,
			Kind:    SymParameter,
			Type:    paramType,
			IsByRef: param.ByRef,
		}
		a.symbols.Define(sym)
	}

	defer a.inRoutine(stmt.Body, false)()

	// A SUB has no return values: empty signature (so `RETURN x` errors).
	a.withReturnTypes(nil, func() {
		a.analyzeBlockStatement(stmt.Body)
	})
}

// analyzeFunctionLiteral handles anonymous FUNCTION/SUB expressions.
// Body is analyzed in a nested scope so it can see (close over) variables
// from enclosing scopes — Go func literals capture automatically at codegen.
func (a *Analyzer) analyzeFunctionLiteral(lit *parser.FunctionLiteral) *Type {
	a.checkLabels(lit.Body)
	a.symbols.EnterScope("__lambda__")
	defer a.symbols.ExitScope()

	paramTypes := make([]*Type, 0, len(lit.Params))
	for _, param := range lit.Params {
		paramType := a.paramType(param)
		paramTypes = append(paramTypes, paramType)
		a.symbols.Define(&Symbol{
			Name:    param.Name.Value,
			Kind:    SymParameter,
			Type:    paramType,
			IsByRef: param.ByRef,
		})
	}

	litRets := make([]*Type, 0, len(lit.ReturnTypes))
	for _, rt := range lit.ReturnTypes {
		litRets = append(litRets, a.resolveTypeSpec(rt))
	}
	// A SUB literal returns nothing; a FUNCTION literal returns litRets.
	a.withReturnTypes(litRets, func() {
		a.analyzeBlockStatement(lit.Body)
	})

	if lit.IsSub {
		return NewSubType(paramTypes)
	}
	return NewFunctionType(paramTypes, litRets)
}

func (a *Analyzer) analyzeFunctionStatement(stmt *parser.FunctionStatement) {
	prevTP := a.typeParams
	a.withTypeParams(stmt.TypeParams, func() {})
	a.typeParams = map[string]string{}
	for _, tp := range stmt.TypeParams {
		a.typeParams[strings.ToUpper(tp.Name.Value)] = tp.Name.Value
	}
	defer func() { a.typeParams = prevTP }()

	a.checkLabels(stmt.Body)
	a.symbols.EnterScope(stmt.Name.Value)
	defer a.symbols.ExitScope()

	// Define parameters
	for _, param := range stmt.Params {
		paramType := a.paramType(param)
		sym := &Symbol{
			Name:    param.Name.Value,
			Kind:    SymParameter,
			Type:    paramType,
			IsByRef: param.ByRef,
		}
		a.symbols.Define(sym)
	}

	rets := make([]*Type, 0, len(stmt.ReturnTypes))
	for _, rt := range stmt.ReturnTypes {
		rets = append(rets, a.resolveTypeSpec(rt))
	}

	// The classic way to return a value is to assign it to the function's
	// own name. Where a body does that, the name is a variable holding the
	// result (a call to it, with brackets, is still a call).
	if len(rets) == 1 && assignsToOwnName(stmt) {
		a.symbols.Define(&Symbol{Name: stmt.Name.Value, Kind: SymVariable, Type: rets[0], Node: stmt})
	}

	defer a.inRoutine(stmt.Body, strings.EqualFold(stmt.Token.Literal, "DEF"))()
	a.withReturnTypes(rets, func() {
		a.analyzeBlockStatement(stmt.Body)
	})
}

// assignsToOwnName reports whether a FUNCTION's body assigns to its name.
func assignsToOwnName(stmt *parser.FunctionStatement) bool {
	found := false
	parser.Inspect(stmt.Body, func(n parser.Node) bool {
		switch s := n.(type) {
		case *parser.FunctionLiteral:
			return false
		case *parser.AssignmentStatement:
			if id, ok := s.Left.(*parser.Identifier); ok && strings.EqualFold(id.Value, stmt.Name.Value) {
				found = true
			}
		}
		return !found
	})
	return found
}

// isResultVariable reports whether a symbol is the variable that stands for
// a FUNCTION's result inside that function.
func isResultVariable(sym *Symbol) bool {
	if sym == nil || sym.Kind != SymVariable {
		return false
	}
	_, ok := sym.Node.(*parser.FunctionStatement)
	return ok
}

func (a *Analyzer) analyzeMethodStatement(stmt *parser.MethodStatement) {
	// Get the receiver type name for scope naming
	var receiverTypeName string
	if stmt.ReceiverType.IsPointer {
		receiverTypeName = stmt.ReceiverType.ElementType.Name
	} else {
		receiverTypeName = stmt.ReceiverType.Name
	}

	defer a.receiverTypeParams(stmt.ReceiverType)()
	a.checkLabels(stmt.Body)
	scopeName := receiverTypeName + "." + stmt.Name.Value
	a.symbols.EnterScope(scopeName)
	defer a.symbols.ExitScope()

	// Define the receiver as a parameter
	receiverType := a.resolveTypeSpec(stmt.ReceiverType)
	receiverSym := &Symbol{
		Name: stmt.ReceiverName.Value,
		Kind: SymParameter,
		Type: receiverType,
	}
	a.symbols.Define(receiverSym)

	// Define parameters
	for _, param := range stmt.Params {
		paramType := a.paramType(param)
		sym := &Symbol{
			Name:    param.Name.Value,
			Kind:    SymParameter,
			Type:    paramType,
			IsByRef: param.ByRef,
		}
		a.symbols.Define(sym)
	}

	rets := make([]*Type, 0, len(stmt.ReturnTypes))
	for _, rt := range stmt.ReturnTypes {
		rets = append(rets, a.resolveTypeSpec(rt))
	}
	defer a.inRoutine(stmt.Body, false)()
	a.withReturnTypes(rets, func() {
		a.analyzeBlockStatement(stmt.Body)
	})
}

func (a *Analyzer) analyzeReturnStatement(stmt *parser.ReturnStatement) {
	valTypes := make([]*Type, len(stmt.Values))
	for i, val := range stmt.Values {
		valTypes[i] = a.analyzeExpression(val)
	}

	// Check the returned values against the enclosing function's signature.
	// Only checked inside a function body — a RETURN at top level is a
	// separate (already-reported) concern. A bare `RETURN` (no values) is
	// always allowed: it's the idiomatic early-exit, and ONERR GOFUNC emits
	// bare returns even from value-returning functions.
	if !a.inFunctionBody || len(stmt.Values) == 0 {
		return
	}

	want := len(a.currentReturnTypes)
	if want == 0 {
		a.error(stmt.Token.Line, "RETURN with a value inside a SUB (a SUB returns nothing)")
		return
	}
	// Tuple forwarding: `RETURN f(...)` where f returns multiple values is
	// valid even when `want > 1` — the single call expands to the full
	// tuple. So a lone call expression is exempt from the count/type check;
	// the call's own arity was validated at its definition, and any real
	// mismatch still surfaces at `go build` (reported at the .dbas line via
	// //line). Without this, multi-return wrapper functions false-positive.
	if len(stmt.Values) == 1 {
		if _, isCall := stmt.Values[0].(*parser.CallExpression); isCall {
			return
		}
	}
	if len(stmt.Values) != want {
		a.error(stmt.Token.Line, "wrong number of return values: expected %d, got %d",
			want, len(stmt.Values))
		return
	}
	// Per-value type check. Skip un-inferable values (nil/Unknown) and any
	// External/Any pairing — IsCompatibleWith already trusts those, and the
	// real check lands at `go build` via //line. This keeps false positives
	// near zero: we only flag a definite DBasic-level mismatch.
	for i, vt := range valTypes {
		exp := a.currentReturnTypes[i]
		if vt == nil || exp == nil || vt.Kind == TypeUnknown || exp.Kind == TypeUnknown {
			continue
		}
		if !exp.IsCompatibleWith(vt) {
			a.error(stmt.Token.Line, "return type mismatch at position %d: cannot return %s as %s",
				i+1, vt.Name, exp.Name)
		}
	}
}

// withReturnTypes runs body with the given enclosing-function return
// signature active, restoring the previous one afterward (so nested
// function literals don't clobber the outer function's signature).
//
// Loop nesting is reset here too. A lambda written inside a loop is a
// separate function, so a CONTINUE in its body has no loop to continue -
// without this reset it would look legal and then fail to compile.
func (a *Analyzer) withReturnTypes(rets []*Type, body func()) {
	prevRets, prevIn, prevLoop := a.currentReturnTypes, a.inFunctionBody, a.loopDepth
	prevLabels, prevPending := a.loopLabels, a.pendingLabel
	a.currentReturnTypes, a.inFunctionBody, a.loopDepth = rets, true, 0
	a.loopLabels, a.pendingLabel = nil, ""
	body()
	a.currentReturnTypes, a.inFunctionBody, a.loopDepth = prevRets, prevIn, prevLoop
	a.loopLabels, a.pendingLabel = prevLabels, prevPending
}

func (a *Analyzer) analyzeLabelStatement(stmt *parser.LabelStatement) {
	sym := &Symbol{
		Name: stmt.Name,
		Kind: SymLabel,
		Node: stmt,
	}
	if err := a.symbols.CurrentScope.DefineLabel(stmt.Name, sym); err != nil {
		a.error(stmt.Token.Line, err.Error())
	}
}

// analyzeOnErrStatement validates ONERR forms. The label / function name
// is resolved lazily at codegen time (labels may appear later in the
// function; handler functions may be defined elsewhere in the file), so
// the only check here is that the target identifier shape is sane.
func (a *Analyzer) analyzeOnErrStatement(stmt *parser.OnErrStatement) {
	if stmt.Action != parser.OnErrClear && stmt.Action != parser.OnErrResumeNext && stmt.Target == nil {
		a.error(stmt.Token.Line, "ONERR target is missing")
	}
}

func (a *Analyzer) analyzeSpawnStatement(stmt *parser.SpawnStatement) {
	a.analyzeExpression(stmt.Call)
}

func (a *Analyzer) analyzeDeferStatement(stmt *parser.DeferStatement) {
	a.analyzeExpression(stmt.Call)
}

func (a *Analyzer) analyzeSendStatement(stmt *parser.SendStatement) {
	valType := a.analyzeExpression(stmt.Value)
	chanType := a.analyzeExpression(stmt.Channel)

	if chanType.Kind == TypeAny || chanType.Kind == TypeExternal {
		return // a channel from Go code: Go checks it
	}
	if chanType.Kind != TypeChannel {
		a.error(stmt.Token.Line, "SEND target must be a channel")
		return
	}

	if !chanType.ElementType.IsCompatibleWith(valType) {
		a.error(stmt.Token.Line, "cannot send %s to channel of %s",
			valType.String(), chanType.ElementType.String())
	}
}

func (a *Analyzer) analyzeReceiveStatement(stmt *parser.ReceiveStatement) {
	varType := a.analyzeExpression(stmt.Variable)
	chanType := a.analyzeExpression(stmt.Channel)

	if chanType.Kind == TypeAny || chanType.Kind == TypeExternal {
		if stmt.OkVar != nil {
			a.analyzeExpression(stmt.OkVar)
		}
		return // a channel from Go code: Go checks it
	}
	if chanType.Kind != TypeChannel {
		a.error(stmt.Token.Line, "RECEIVE source must be a channel")
		return
	}

	if !varType.IsCompatibleWith(chanType.ElementType) {
		a.error(stmt.Token.Line, "cannot receive %s from channel of %s",
			chanType.ElementType.String(), varType.String())
	}

	// The optional comma-ok target must be a boolean-compatible slot.
	if stmt.OkVar != nil {
		okType := a.analyzeExpression(stmt.OkVar)
		if !okType.IsCompatibleWith(BooleanType) {
			a.error(stmt.Token.Line, "RECEIVE comma-ok target must be BOOLEAN, got %s", okType.String())
		}
	}
}

func (a *Analyzer) analyzeBlockStatement(block *parser.BlockStatement) {
	if block == nil {
		return
	}
	for i, stmt := range block.Statements {
		// A label on the line before a loop is that loop's name, for
		// EXIT FOR name and CONTINUE name.
		a.pendingLabel = ""
		if i > 0 {
			if ls, ok := block.Statements[i-1].(*parser.LabelStatement); ok && ls != nil {
				a.pendingLabel = ls.Name
			}
		}
		a.analyzeStatement(stmt)
	}
	a.pendingLabel = ""
}

// analyzeExpression works out the type of an expression, reporting anything
// wrong with it, and remembers the answer for the code generator.
func (a *Analyzer) analyzeExpression(expr parser.Expression) *Type {
	if expr == nil {
		return VoidType
	}
	t := a.typeOfExpression(expr)
	if t == nil {
		t = AnyType
	}
	a.info.ExprTypes[expr] = t
	return t
}

func (a *Analyzer) typeOfExpression(expr parser.Expression) *Type {
	switch e := expr.(type) {
	case *parser.Identifier:
		return a.analyzeIdentifier(e)
	case *parser.IntegerLiteral:
		return IntegerType
	case *parser.FloatLiteral:
		return DoubleType
	case *parser.StringLiteral:
		return StringType
	case *parser.BooleanLiteral:
		return BooleanType
	case *parser.NilLiteral:
		return AnyType
	case *parser.JSONLiteral:
		return JSONType
	case *parser.ArrayLiteral:
		return a.analyzeArrayLiteral(e)
	case *parser.PrefixExpression:
		return a.analyzePrefixExpression(e)
	case *parser.InfixExpression:
		return a.analyzeInfixExpression(e)
	case *parser.CallExpression:
		return a.analyzeCallExpression(e)
	case *parser.IndexExpression:
		return a.analyzeIndexExpression(e)
	case *parser.MemberExpression:
		return a.analyzeMemberExpression(e)
	case *parser.AddressOfExpression:
		innerType := a.analyzeExpression(e.Value)
		return NewPointerType(innerType)
	case *parser.DereferenceExpression:
		innerType := a.analyzeExpression(e.Value)
		if innerType.Kind != TypePointer {
			a.error(e.Token.Line, "cannot dereference non-pointer type")
			return AnyType
		}
		return innerType.ElementType
	case *parser.MakeChanExpression:
		if e.Size != nil {
			a.analyzeExpression(e.Size)
		}
		elem := e.ChannelType
		if elem != nil && elem.IsChannel && elem.ElementType != nil {
			elem = elem.ElementType // MAKE_CHAN(CHAN OF T, n) is the same as MAKE_CHAN(T, n)
		}
		return NewChannelType(a.resolveTypeSpec(elem))
	case *parser.ByteStringLiteral:
		return BytesType
	case *parser.SliceLiteral:
		for _, el := range e.Elements {
			a.analyzeExpression(el)
		}
		if e.ElemSpec != nil {
			return NewSliceType(a.resolveTypeSpec(e.ElemSpec))
		}
		if t := TypeFromName(e.ElementType); t != nil {
			return NewSliceType(t)
		}
		if t := a.types.Lookup(e.ElementType); t != nil {
			return NewSliceType(t)
		}
		return NewSliceType(AnyType)
	case *parser.ConvertExpression:
		a.analyzeExpression(e.Value)
		return a.resolveTypeSpec(e.Type)
	case *parser.CompositeLiteral:
		return a.analyzeCompositeLiteral(e)
	case *parser.ReceiveExpression:
		chanType := a.analyzeExpression(e.Channel)
		if chanType.Kind == TypeAny || chanType.Kind == TypeExternal {
			return AnyType
		}
		if chanType.Kind != TypeChannel {
			a.error(e.Token.Line, "cannot receive from non-channel type")
			return AnyType
		}
		return chanType.ElementType
	case *parser.SpreadExpression:
		// The spread's type is the element type of the slice being spread;
		// callers that care about variadic forwarding treat it transparently.
		sliceType := a.analyzeExpression(e.Value)
		if sliceType != nil && sliceType.Kind == TypeArray {
			return sliceType.ElementType
		}
		return sliceType
	case *parser.TypeAssertionExpression:
		// Analyze the value being asserted
		a.analyzeExpression(e.Value)
		// Return the target type
		return a.resolveTypeSpec(e.TargetType)
	case *parser.FunctionLiteral:
		return a.analyzeFunctionLiteral(e)
	case *parser.StructLiteral:
		// Analyze struct literal fields
		for _, name := range e.Order {
			a.analyzeExpression(e.Fields[name])
		}
		for _, el := range e.Elements {
			a.analyzeExpression(el)
		}
		// Look up the struct type
		if a.types != nil {
			if t := a.types.Lookup(e.TypeName); t != nil {
				a.canonicalizeStructLiteral(e, t)
				return t
			}
		}
		// Return a placeholder struct type
		return &Type{Kind: TypeStruct, Name: e.TypeName}
	default:
		return AnyType
	}
}

func (a *Analyzer) analyzeIdentifier(ident *parser.Identifier) *Type {
	// Special case: blank identifier "_" is always valid (discards value)
	if ident.Value == "_" {
		return AnyType
	}
	// An imported package: `time` in time.Now() is the package, even though
	// there is also a built-in function called Time.
	if a.isPackageName(ident.Value) {
		return AnyType
	}
	sym := a.resolveName(ident.Value)
	if sym == nil {
		// A classic name for a built-in: DATE$, TIME$ ...
		sym = a.builtinBySuffix(ident.Value)
		if sym == nil {
			sym = a.implicitVariable(ident, 0)
		}
		if sym == nil {
			if a.dotImport {
				return AnyType // a name from the dot-imported package, perhaps
			}
			a.error(ident.Token.Line, "undefined: %s", ident.Value)
			return AnyType
		}
	}
	// From here on the name is spelled the way it was declared. BASIC does
	// not care about letter case; the Go we generate does.
	ident.Value = sym.Name

	// A built-in that takes nothing may be written without brackets, as
	// RND, TIMER and DATE$ always were: its value is the result of calling it.
	if sym.Builtin && sym.Type != nil && sym.Type.Kind == TypeFunction &&
		len(sym.Type.ParamTypes) == 0 && !sym.Type.Variadic {
		a.info.BuiltinValues[ident] = true
		return sym.Type.ReturnTypes[0]
	}
	return sym.Type
}

// canonicalizeStructLiteral respells the field names of a struct literal the
// way the TYPE declared them, and reports any the type does not have.
func (a *Analyzer) canonicalizeStructLiteral(lit *parser.StructLiteral, t *Type) {
	if t.Kind != TypeStruct || len(lit.Order) != len(lit.Fields) {
		return
	}
	fields := make(map[string]parser.Expression, len(lit.Fields))
	order := make([]string, 0, len(lit.Order))
	for _, written := range lit.Order {
		name := written
		field, known := a.findField(t, written)
		switch {
		case field != nil:
			name = field.Name
		case a.embeddedName(t, written) != "":
			name = a.embeddedName(t, written) // Outer{Inner: ...}: an embedded type is a field too
		case known:
			a.error(lit.Token.Line, "type %s has no field %s", t.Name, written)
		}
		fields[name] = lit.Fields[written]
		order = append(order, name)
	}
	lit.Fields, lit.Order = fields, order
}

func (a *Analyzer) analyzeArrayLiteral(arr *parser.ArrayLiteral) *Type {
	if len(arr.Elements) == 0 {
		return NewSliceType(AnyType)
	}

	elemType := a.analyzeExpression(arr.Elements[0])
	for _, elem := range arr.Elements[1:] {
		t := a.analyzeExpression(elem)
		if !elemType.IsCompatibleWith(t) {
			a.error(arr.Token.Line, "inconsistent array element types")
		}
	}

	return NewSliceType(elemType)
}

func (a *Analyzer) analyzePrefixExpression(expr *parser.PrefixExpression) *Type {
	rightType := a.analyzeExpression(expr.Right)

	switch expr.Operator {
	case "-":
		if !rightType.IsNumeric() && !rightType.IsComplex() {
			a.error(expr.Token.Line, "cannot negate non-numeric type")
		}
		return rightType
	case "+":
		if !rightType.IsNumeric() && !rightType.IsComplex() && rightType.Kind != TypeAny && rightType.Kind != TypeExternal {
			a.error(expr.Token.Line, "unary + needs a number, got %s", rightType.String())
		}
		return rightType
	case "NOT":
		// Boolean is canonical; numeric values use truthiness (0 = false).
		// External Go types and ANY are passed through; codegen wraps if needed.
		if rightType.Kind != TypeBoolean && !rightType.IsNumeric() &&
			rightType.Kind != TypeAny && rightType.Kind != TypeExternal {
			a.error(expr.Token.Line, "NOT requires boolean or numeric operand")
		}
		return BooleanType
	default:
		return rightType
	}
}

// logicalOperandOK accepts boolean, numeric, or "trust the user" types
// (ANY / external Go types) for AND/OR/XOR operands.
func logicalOperandOK(t *Type) bool {
	if t == nil {
		return false
	}
	return t.Kind == TypeBoolean || t.IsNumeric() ||
		t.Kind == TypeAny || t.Kind == TypeExternal
}

func (a *Analyzer) analyzeInfixExpression(expr *parser.InfixExpression) *Type {
	leftType := a.analyzeExpression(expr.Left)
	rightType := a.analyzeExpression(expr.Right)

	switch expr.Operator {
	case "<<", ">>":
		if (!leftType.IsInteger() && leftType.Kind != TypeAny && leftType.Kind != TypeExternal) ||
			(!rightType.IsInteger() && rightType.Kind != TypeAny && rightType.Kind != TypeExternal) {
			a.error(expr.Token.Line, "%s shifts whole numbers", expr.Operator)
		}
		return leftType

	case "+", "-", "*", "/", "\\":
		// Allow AnyType for external constants (e.g., walk.MsgBoxYesNo + walk.MsgBoxIconQuestion)
		if leftType.Kind == TypeAny || rightType.Kind == TypeAny {
			return AnyType
		}
		if leftType.Kind == TypeExternal || rightType.Kind == TypeExternal {
			// A Go type with arithmetic of its own (time.Duration ...).
			if leftType.Kind == TypeExternal {
				return leftType
			}
			return rightType
		}
		if expr.Operator == "\\" && leftType.IsNumeric() && rightType.IsNumeric() {
			// Integer division always gives a whole number.
			if leftType.IsInteger() && rightType.IsInteger() {
				return PromoteNumeric(leftType, rightType)
			}
			return IntegerType
		}
		if !leftType.IsNumeric() || !rightType.IsNumeric() {
			// String concatenation
			if expr.Operator == "+" && leftType.Kind == TypeString && rightType.Kind == TypeString {
				return StringType
			}
			a.error(expr.Token.Line, "arithmetic operators require numeric operands")
			return AnyType
		}
		return a.arithmeticType(expr.Operator, expr.Left, expr.Right, leftType, rightType)

	case "&":
		// String concatenation
		return StringType

	case "MOD":
		// A fractional operand is rounded to a whole number first, as in
		// classic BASIC: 7.5 MOD 2 is 8 MOD 2.
		loose := func(t *Type) bool { return t.IsNumeric() || t.Kind == TypeAny || t.Kind == TypeExternal }
		if !loose(leftType) || !loose(rightType) {
			a.error(expr.Token.Line, "MOD requires numeric operands")
		}
		if leftType.IsInteger() && rightType.IsInteger() {
			return PromoteNumeric(leftType, rightType)
		}
		return IntegerType

	case "^":
		if !leftType.IsNumeric() || !rightType.IsNumeric() {
			a.error(expr.Token.Line, "exponentiation requires numeric operands")
		}
		return DoubleType

	case "=", "<>", "<", ">", "<=", ">=":
		return BooleanType

	case "AND", "OR", "XOR", "EQV", "IMP":
		// Allow boolean (canonical) or numeric/any/external operands.
		// Numeric operands use truthiness (0 = false); codegen wraps them.
		if !logicalOperandOK(leftType) || !logicalOperandOK(rightType) {
			a.error(expr.Token.Line, "logical operators require boolean or numeric operands")
		}
		return BooleanType

	default:
		return AnyType
	}
}

// memberMethod returns the symbol of the method a member expression calls
// when the object is one of the program's own types, respelling the member
// the way the method was declared. It returns nil for Go methods.
//
// nargs is the number of arguments it is being called with.
func (a *Analyzer) memberMethod(mem *parser.MemberExpression, nargs int) *Symbol {
	if sym := a.methodExpression(mem, nargs); sym != nil {
		return sym // Type.Method(receiver, args...)
	}
	if id, ok := mem.Object.(*parser.Identifier); ok && (a.resolveName(id.Value) == nil || a.isPackageName(id.Value)) {
		// A bare name we do not know is most likely a package, which we
		// know only by its import path. Leave it for Go to judge.
		return nil
	}
	objType := a.analyzeExpression(mem.Object)
	sym := a.methodSymbol(objType, mem.Member.Value)
	if sym == nil {
		return nil
	}
	if node, ok := sym.Node.(*parser.MethodStatement); ok && node.Name != nil {
		mem.Member.Value = node.Name.Value
	} else if i := strings.LastIndex(sym.Name, "."); i >= 0 {
		mem.Member.Value = sym.Name[i+1:] // an INTERFACE method, as declared
	}
	return sym
}

func (a *Analyzer) analyzeCallExpression(call *parser.CallExpression) *Type {
	// Check if this is an external Go package function call
	if mem, ok := call.Function.(*parser.MemberExpression); ok {
		// A method of one of the program's own types: we know what it gives
		// back. Anything else is Go's business -- analyze the arguments but
		// don't check types.
		method := a.memberMethod(mem, len(call.Arguments))
		// rec.scores(3): brackets after a field that is an array pick an
		// element, as they do after an array variable.
		if method == nil && len(call.Arguments) > 0 {
			if ft := a.arrayFieldType(mem); ft != nil {
				call.IsIndex = true
				a.info.ExprTypes[mem] = ft
				return a.subscriptType(call, ft, mem.Member.Value)
			}
		}
		for _, arg := range call.Arguments {
			a.analyzeExpression(arg)
		}
		if method != nil && method.Type != nil {
			if len(method.Type.ReturnTypes) > 0 {
				return method.Type.ReturnTypes[0]
			}
			return VoidType
		}
		return AnyType
	}

	if ident, ok := call.Function.(*parser.Identifier); ok {
		sym := a.resolveName(ident.Value)
		if isResultVariable(sym) {
			// Name(...) inside FUNCTION Name is a call to it, not its result.
			sym = a.symbols.GlobalScope.ResolveLocal(ident.Value)
		}

		// scores(3): brackets after a list or map variable pick an element,
		// as they did in every classic BASIC.
		if sym != nil && (sym.Kind == SymVariable || sym.Kind == SymParameter) && indexableKind(sym.Type) && len(call.Arguments) > 0 {
			call.IsIndex = true
			ident.Value = sym.Name
			a.info.ExprTypes[ident] = sym.Type
			return a.subscriptType(call, sym.Type, sym.Name)
		}

		// Celsius(x), Names(list): converting to one of the program's own
		// types works the same way as converting to a built-in one.
		if sym == nil && len(call.Arguments) == 1 {
			if t := a.types.Lookup(ident.Value); t != nil && t.Name != "" {
				a.analyzeExpression(call.Arguments[0])
				call.ConvertTo = t.Name
				return t
			}
		}

		// RUNE("a"), BYTE("a"): the character itself, as a number -- what
		// Go writes 'a'.
		if sym == nil && len(call.Arguments) == 1 {
			if lit, ok := call.Arguments[0].(*parser.StringLiteral); ok {
				switch strings.ToUpper(ident.Value) {
				case "RUNE":
					a.analyzeExpression(lit)
					if utf8.RuneCountInString(lit.Value) != 1 {
						a.errorWithHint(call.Token.Line, "RUNE(%q) needs exactly one character",
							"RUNE(\"a\") is the character a; for a whole string use []RUNE(text)", lit.Value)
					}
					return RuneType
				case "BYTE":
					a.analyzeExpression(lit)
					if len(lit.Value) != 1 {
						a.errorWithHint(call.Token.Line, "BYTE(%q) needs exactly one single-byte character",
							"BYTE(\"a\") is the byte 97; for a whole string use []BYTE(text)", lit.Value)
					}
					return ByteType
				}
			}
		}

		// DOUBLE(n), UINT16(x), STRING(bytes): a type name used as a
		// function converts to that type.
		if sym == nil && len(call.Arguments) == 1 {
			if t := convertibleTypeName(ident.Value); t != nil {
				a.analyzeExpression(call.Arguments[0])
				if !strings.EqualFold(ident.Value, "STRING") {
					call.ConvertTo = t.GoType()
				}
				return t
			}
		}

		// The built-ins whose shape a plain signature cannot describe.
		written := ident.Value
		if sym == nil {
			sym = a.builtinBySuffix(ident.Value)
			if sym != nil {
				ident.Value = sym.Name
			}
		}
		// OPTION IMPLICIT: brackets after a name nothing declares make it
		// an array with the classic bounds.
		if sym == nil && len(call.Arguments) > 0 {
			if sym = a.implicitVariable(ident, len(call.Arguments)); sym != nil {
				call.IsIndex = true
				a.info.ExprTypes[ident] = sym.Type
				return a.subscriptType(call, sym.Type, sym.Name)
			}
		}
		if sym != nil && sym.Builtin {
			switch sym.Name {
			case "IIf":
				ident.Value = sym.Name
				if len(call.Arguments) != 3 {
					a.error(call.Token.Line, "IIf takes three arguments: IIf(condition, valueIfTrue, valueIfFalse)")
					return AnyType
				}
				if ct := a.analyzeExpression(call.Arguments[0]); !isTruthy(ct) {
					a.error(call.Token.Line, "the first argument of IIf must be a condition")
				}
				t := a.analyzeExpression(call.Arguments[1])
				other := a.analyzeExpression(call.Arguments[2])
				if t.IsNumeric() && other.IsNumeric() {
					return PromoteNumeric(t, other)
				}
				return t
			case "UBound", "LBound":
				// UBOUND(a, 2): the bound of the second subscript.
				if len(call.Arguments) == 2 {
					ident.Value = sym.Name
					a.analyzeExpression(call.Arguments[0])
					a.analyzeExpression(call.Arguments[1])
					if n, ok := a.constInt(call.Arguments[1]); !ok || n < 1 {
						a.errorWithHint(call.Token.Line, "the second argument of %s says which subscript, counting from 1, as a plain number",
							"for example UBOUND(grid, 2)", strings.ToUpper(sym.Name))
					}
					return IntegerType
				}
			case "Input":
				// INPUT$(n) and INPUT$(n, #file) read that many characters.
				if strings.EqualFold(written, "INPUT$") && len(call.Arguments) >= 1 && len(call.Arguments) <= 2 {
					first := a.analyzeExpression(call.Arguments[0])
					if first.IsNumeric() || len(call.Arguments) == 2 {
						ident.Value = "InputChars"
						if len(call.Arguments) == 2 {
							a.analyzeExpression(call.Arguments[1])
						}
						return StringType
					}
				}
			case "Mid":
				// MID$(s, start) runs to the end of the string.
				if len(call.Arguments) == 2 {
					ident.Value = sym.Name
					a.analyzeExpression(call.Arguments[0])
					a.analyzeExpression(call.Arguments[1])
					return StringType
				}
			case "Instr":
				// INSTR(start, s, find) begins looking part-way along.
				if len(call.Arguments) == 3 {
					ident.Value = "InstrFrom"
					for _, arg := range call.Arguments {
						a.analyzeExpression(arg)
					}
					return IntegerType
				}
			case "Rnd":
				// RND(1): the argument was always decoration.
				if len(call.Arguments) == 1 {
					ident.Value = sym.Name
					a.analyzeExpression(call.Arguments[0])
					call.Arguments = nil
					return DoubleType
				}
			case "Abs":
				// The absolute value of a whole number is a whole number.
				if len(call.Arguments) == 1 {
					ident.Value = sym.Name
					if t := a.analyzeExpression(call.Arguments[0]); t.IsNumeric() {
						return t
					}
					return DoubleType
				}
			case "Min", "Max":
				// Likewise the smaller or larger of two whole numbers.
				if len(call.Arguments) == 2 {
					ident.Value = sym.Name
					l := a.analyzeExpression(call.Arguments[0])
					r := a.analyzeExpression(call.Arguments[1])
					if l.IsNumeric() && r.IsNumeric() {
						return PromoteNumeric(l, r)
					}
					return DoubleType
				}
			}
		}
	}

	// Check for Go builtin functions that need special handling
	if ident, ok := call.Function.(*parser.Identifier); ok {
		upper := strings.ToUpper(ident.Value)
		// Go's own built-ins, unless the program has something of the name.
		if a.resolveName(ident.Value) == nil {
			switch upper {
			case "CLEAR":
				// CLEAR(m) empties a map; CLEAR(xs) zeroes a list.
				if len(call.Arguments) == 1 {
					a.analyzeExpression(call.Arguments[0])
					return VoidType
				}
			case "PRINTLN":
				for _, arg := range call.Arguments {
					a.analyzeExpression(arg)
				}
				return VoidType
			case "COMPLEX":
				if len(call.Arguments) == 2 {
					re, im := a.analyzeExpression(call.Arguments[0]), a.analyzeExpression(call.Arguments[1])
					if re.Kind == TypeSingle && im.Kind == TypeSingle {
						return Complex64Type
					}
					return Complex128Type
				}
			case "REAL", "IMAG":
				if len(call.Arguments) == 1 {
					if a.analyzeExpression(call.Arguments[0]) == Complex64Type {
						return SingleType
					}
					return DoubleType
				}
			}
		}
		switch upper {
		case "APPEND":
			// APPEND(slice, element...) returns the same slice type
			if len(call.Arguments) >= 1 {
				sliceType := a.analyzeExpression(call.Arguments[0])
				for _, arg := range call.Arguments[1:] {
					a.analyzeExpression(arg)
				}
				return sliceType
			}
			return AnyType
		case "LEN":
			// LEN works on strings, slices, arrays, maps, channels
			if len(call.Arguments) == 1 {
				argType := a.analyzeExpression(call.Arguments[0])
				switch argType.Kind {
				case TypeString, TypeSlice, TypeArray, TypeJSON, TypeChannel, TypeBytes, TypeMap:
					return IntegerType
				}
			}
			// Fall through to regular Len builtin for strings
		case "CAP":
			// CAP works on slices, arrays, channels
			if len(call.Arguments) == 1 {
				a.analyzeExpression(call.Arguments[0])
				return IntegerType
			}
			return AnyType
		case "MAKE":
			// MAKE(type, len, cap) - type determines return
			for _, arg := range call.Arguments {
				a.analyzeExpression(arg)
			}
			return AnyType
		case "COPY":
			// COPY(dst, src) returns int
			for _, arg := range call.Arguments {
				a.analyzeExpression(arg)
			}
			return IntegerType
		case "DELETE":
			// DELETE(map, key) returns nothing
			for _, arg := range call.Arguments {
				a.analyzeExpression(arg)
			}
			return VoidType
		case "CLOSE":
			// CLOSE(channel) returns nothing
			for _, arg := range call.Arguments {
				a.analyzeExpression(arg)
			}
			return VoidType
		case "PANIC", "RECOVER", "STRING", "RUNE", "BYTE":
			// Handle other Go builtins
			for _, arg := range call.Arguments {
				a.analyzeExpression(arg)
			}
			return AnyType
		case "NEW":
			// NEW takes a type name, not a variable expression
			// The argument should be resolved as a type, not analyzed as an expression
			if len(call.Arguments) == 1 {
				if ident, ok := call.Arguments[0].(*parser.Identifier); ok {
					// Check if it's a known type
					if t := a.types.Lookup(ident.Value); t != nil {
						return NewPointerType(t)
					}
					// Check if it's a built-in type
					if t := TypeFromName(ident.Value); t != nil {
						return NewPointerType(t)
					}
					// Otherwise, assume it's an external type
					return AnyType
				}
			}
			return AnyType
		}
	}

	sym := a.resolveFunctionCall(call)
	if sym == nil {
		return AnyType
	}

	if sym.Type == nil || (sym.Type.Kind != TypeFunction && sym.Type.Kind != TypeSub) {
		// A variable holding a Go function value, or something else we
		// cannot see into: leave the call to Go.
		for _, arg := range call.Arguments {
			a.analyzeExpression(arg)
		}
		return AnyType
	}

	// Check argument count
	if sym.Type.Variadic {
		// Variadic functions require at least the defined params
		if len(call.Arguments) < len(sym.Type.ParamTypes) {
			a.error(call.Token.Line, "wrong number of arguments: expected at least %d, got %d",
				len(sym.Type.ParamTypes), len(call.Arguments))
		}
	} else {
		// Non-variadic functions require exact match
		if len(call.Arguments) != len(sym.Type.ParamTypes) {
			a.error(call.Token.Line, "wrong number of arguments: expected %d, got %d",
				len(sym.Type.ParamTypes), len(call.Arguments))
		}
	}

	// Check argument types (only for defined params, not variadic args)
	for i, arg := range call.Arguments {
		if i >= len(sym.Type.ParamTypes) {
			// For variadic functions, still analyze extra args but don't type-check them
			if sym.Type.Variadic {
				a.analyzeExpression(arg)
			}
			break
		}
		argType := a.analyzeExpression(arg)
		if !sym.Type.ParamTypes[i].IsCompatibleWith(argType) {
			a.error(call.Token.Line, "argument %d type mismatch", i+1)
		}
	}

	if len(sym.Type.ReturnTypes) > 0 {
		return sym.Type.ReturnTypes[0]
	}
	return VoidType
}

func (a *Analyzer) resolveFunctionCall(call *parser.CallExpression) *Symbol {
	switch fn := call.Function.(type) {
	case *parser.Identifier:
		sym := a.resolveName(fn.Value)
		if isResultVariable(sym) {
			sym = a.symbols.GlobalScope.ResolveLocal(fn.Value)
		}
		if sym == nil {
			sym = a.builtinBySuffix(fn.Value)
		}
		if sym == nil {
			if a.dotImport {
				// It may come from the dot-imported package; Go will say.
				return &Symbol{Name: fn.Value, Kind: SymFunction}
			}
			a.error(call.Token.Line, "undefined function: %s", fn.Value)
			return nil
		}
		// Spell the name the way it was declared (see analyzeIdentifier).
		fn.Value = sym.Name
		a.info.ExprTypes[fn] = sym.Type
		return sym
	case *parser.MemberExpression:
		if method := a.memberMethod(fn, len(call.Arguments)); method != nil {
			return method
		}
		// Package.Function call
		// For Go package calls, we return a placeholder
		return &Symbol{
			Name: fn.Member.Value,
			Kind: SymFunction,
			Type: NewFunctionType(nil, []*Type{AnyType}),
		}
	default:
		// Calling whatever an expression gives back -- f(1)(2), handlers[i]()
		a.analyzeExpression(call.Function)
		return nil
	}
}

func (a *Analyzer) analyzeIndexExpression(expr *parser.IndexExpression) *Type {
	leftType := a.analyzeExpression(expr.Left)

	// Analyze index if present
	if expr.Index != nil {
		indexType := a.analyzeExpression(expr.Index)
		// Maps can be keyed by anything; arrays/slices/strings/bytes need integers.
		if leftType.Kind == TypeMap {
			if leftType.KeyType != nil && !leftType.KeyType.IsCompatibleWith(indexType) {
				a.error(expr.Token.Line, "map key type mismatch: expected %s, got %s",
					leftType.KeyType.String(), indexType.String())
			}
		} else if leftType.Kind == TypeAny || leftType.Kind == TypeExternal || leftType.Kind == TypeJSON ||
			(leftType.Kind == TypePointer && leftType.ElementType != nil && leftType.ElementType.Kind == TypeExternal) {
			// A Go value we cannot see into may be a map keyed by anything
			// (http.Header, url.Values): Go checks the key.
		} else if !indexType.IsInteger() && indexType.Kind != TypeAny && indexType.Kind != TypeExternal {
			a.error(expr.Token.Line, "array index must be integer")
		}
	}
	if expr.Max != nil {
		maxType := a.analyzeExpression(expr.Max)
		if !maxType.IsInteger() && maxType.Kind != TypeAny && maxType.Kind != TypeExternal {
			a.error(expr.Token.Line, "slice capacity limit must be integer")
		}
		if leftType.Kind == TypeString {
			a.error(expr.Token.Line, "a STRING cannot be sliced with a capacity limit (s[lo:hi:max])")
		}
	}

	// Analyze end index if present (for slice operations)
	if expr.End != nil {
		endType := a.analyzeExpression(expr.End)
		if !endType.IsInteger() && endType.Kind != TypeAny && endType.Kind != TypeExternal {
			a.error(expr.Token.Line, "slice end index must be integer")
		}
	}

	// For slice operations [start:end], return the same slice/array type
	if expr.IsSlice {
		switch leftType.Kind {
		case TypeArray, TypeSlice:
			return NewSliceType(leftType.ElementType)
		case TypeString:
			return StringType
		case TypeBytes:
			return BytesType
		case TypeAny, TypeExternal:
			return AnyType // a Go value we cannot see into: Go checks it
		default:
			a.error(expr.Token.Line, "cannot slice type %s", leftType.String())
			return AnyType
		}
	}

	// For regular indexing [index], return the element type
	switch leftType.Kind {
	case TypeArray, TypeSlice:
		return leftType.ElementType
	case TypeMap:
		return leftType.ElementType
	case TypeString:
		return ByteType // character code
	case TypeBytes:
		return ByteType // byte value
	case TypeJSON, TypeAny, TypeExternal:
		// JSON, or a Go value we cannot see into: Go checks it.
		return AnyType
	case TypePointer:
		if leftType.ElementType != nil && leftType.ElementType.Kind == TypeExternal {
			return AnyType
		}
	}
	a.error(expr.Token.Line, "cannot index type %s", leftType.String())
	return AnyType
}

func (a *Analyzer) analyzeMemberExpression(expr *parser.MemberExpression) *Type {
	// Account.Deposit: a method named through its type is a function that
	// takes the receiver as its first argument.
	if method := a.methodExpression(expr, -1); method != nil && method.Type != nil {
		recv := a.types.Lookup(expr.Object.(*parser.Identifier).Value)
		if expr.PtrRecv {
			recv = NewPointerType(recv)
		}
		params := append([]*Type{recv}, method.Type.ParamTypes...)
		t := NewFunctionType(params, method.Type.ReturnTypes)
		t.Variadic = method.Type.Variadic
		return t
	}
	objType := a.analyzeExpression(expr.Object)

	// Check for package access
	if ident, ok := expr.Object.(*parser.Identifier); ok {
		if a.isPackageName(ident.Value) {
			// This is a package member access
			return AnyType
		}
	}

	if objType.Kind == TypeJSON {
		return AnyType
	}

	// Handle struct field access, directly or through a pointer
	structType := objType
	if objType.Kind == TypePointer && objType.ElementType != nil && objType.ElementType.Kind == TypeStruct {
		structType = objType.ElementType
	}
	if structType.Kind == TypeStruct {
		field, known := a.findField(structType, expr.Member.Value)
		if field != nil {
			// Spell the field the way the TYPE declared it.
			expr.Member.Value = field.Name
			return field.Type
		}
		// Not a field: a method used as a value, perhaps.
		if method := a.methodSymbol(structType, expr.Member.Value); method != nil {
			if node, ok := method.Node.(*parser.MethodStatement); ok && node.Name != nil {
				expr.Member.Value = node.Name.Value
			}
			return method.Type
		}
		// An embedded type is reached by its own name: car.Engine.
		if name := a.embeddedName(structType, expr.Member.Value); name != "" {
			expr.Member.Value = name
			if t := a.types.Lookup(name); t != nil {
				return t
			}
			return AnyType
		}
		if !known || structType.Implements != "" {
			return AnyType // may come from an embedded Go type
		}
		a.error(expr.Token.Line, "type %s has no field %s", structType.Name, expr.Member.Value)
		return AnyType
	}

	// Handle external Go type field/method access
	// We can't validate these at compile time, let Go handle it
	if objType.Kind == TypeExternal {
		return AnyType
	}

	// Handle pointer to external type field access
	if objType.Kind == TypePointer && objType.ElementType != nil && objType.ElementType.Kind == TypeExternal {
		return AnyType
	}

	// Allow member access on AnyType (for chained access on external types)
	if objType.Kind == TypeAny {
		return AnyType
	}

	a.error(expr.Token.Line, "cannot access member of type %s", objType.String())
	return AnyType
}

// GetAllFunctions returns all declared functions and subs
func (a *Analyzer) GetAllFunctions() []*Symbol {
	var funcs []*Symbol
	for _, sym := range a.symbols.GlobalScope.AllSymbols() {
		if sym.Kind == SymFunction || sym.Kind == SymSub {
			funcs = append(funcs, sym)
		}
	}
	return funcs
}

// GetMainSub returns the Main sub if it exists
func (a *Analyzer) GetMainSub() *Symbol {
	sym := a.symbols.GlobalScope.Resolve("MAIN")
	if sym != nil && sym.Kind == SymSub {
		return sym
	}
	return nil
}

// HasMain checks if the program has a Main sub
func (a *Analyzer) HasMain() bool {
	return a.GetMainSub() != nil
}
