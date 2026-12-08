package analyzer

import (
	"strings"

	"github.com/zditech/dbasic/pkg/parser"
)

// This file holds the analysis of the second batch of classic-BASIC
// features: explicit array bounds, fixed-length strings, record files, and
// the built-ins behind the statements that are a function call written
// without brackets.

// registerClassicBuiltins adds the built-ins of that batch. Several are
// reached only through a statement (NAME a AS b calls RenameFile), but each
// is an ordinary function a program may also call by name.
func (a *Analyzer) registerClassicBuiltins() {
	str, num, lng := []*Type{StringType}, []*Type{IntegerType}, []*Type{LongType}
	none := []*Type{}

	// Run-time errors: ERROR n, ERR, ERL.
	a.addBuiltin("RaiseError", num, none)
	a.addBuiltin("Err", none, num)
	a.addBuiltin("Erl", none, num)

	// The keyboard, the screen and the printer.
	a.addBuiltin("SleepKey", none, none)
	a.addBuiltin("InKey", none, str)             // INKEY$
	a.addVariadicBuiltin("InputChars", num, str) // INPUT$(n) / INPUT$(n, #file)
	a.addBuiltin("CsrLin", none, num)
	a.addBuiltin("Pos", []*Type{AnyType}, num)
	a.addBuiltin("Width", []*Type{IntegerType, IntegerType}, none)
	a.addBuiltin("ViewPrint", []*Type{IntegerType, IntegerType}, none)

	// Strings: LSET / RSET and the number-to-bytes conversions.
	a.addBuiltin("LSetStr", []*Type{StringType, StringType}, str)
	a.addBuiltin("RSetStr", []*Type{StringType, StringType}, str)
	a.addBuiltin("MKI", num, str)
	a.addBuiltin("MKL", lng, str)
	a.addBuiltin("MKS", []*Type{SingleType}, str)
	a.addBuiltin("MKD", []*Type{DoubleType}, str)
	a.addBuiltin("CVI", str, num)
	a.addBuiltin("CVL", str, lng)
	a.addBuiltin("CVS", str, []*Type{SingleType})
	a.addBuiltin("CVD", str, []*Type{DoubleType})

	// Files and folders.
	a.addBuiltin("LOF", num, lng)
	a.addBuiltin("LOC", num, lng)
	a.addBuiltin("Seek", num, lng)
	a.addBuiltin("SeekFile", []*Type{IntegerType, LongType}, none)
	a.addBuiltin("RenameFile", []*Type{StringType, StringType}, none)
	a.addBuiltin("Kill", str, none)
	a.addBuiltin("ChDir", str, none)
	a.addBuiltin("Files", str, none)

	// The world outside the program.
	a.addBuiltin("ShellRun", str, none)
	a.addBuiltin("SetEnvPair", str, none)
	a.addBuiltin("Command", none, str)
	a.addBuiltin("Fre", []*Type{AnyType}, lng)
	a.addBuiltin("Chain", str, none)
	a.addBuiltin("Run", str, none)
}

// errorOnce reports a message unless the very same one has been reported
// for that line already.
func (a *Analyzer) errorOnce(line int, msg, hint string) {
	key := msg + "\x00" + hint + "\x00" + string(rune(line))
	if a.said[key] {
		return
	}
	if a.said == nil {
		a.said = map[string]bool{}
	}
	a.said[key] = true
	a.errorWithHint(line, "%s", hint, msg)
}

// constInt works out a whole number that is known when compiling: a number,
// a CONST, or arithmetic on those.
func (a *Analyzer) constInt(e parser.Expression) (int, bool) {
	return a.constIntDepth(e, 0)
}

func (a *Analyzer) constIntDepth(e parser.Expression, depth int) (int, bool) {
	if depth > 32 {
		return 0, false
	}
	switch n := e.(type) {
	case *parser.IntegerLiteral:
		if n == nil {
			return 0, false
		}
		return int(n.Value), true
	case *parser.PrefixExpression:
		if n == nil {
			return 0, false
		}
		v, ok := a.constIntDepth(n.Right, depth+1)
		switch {
		case !ok:
		case n.Operator == "-":
			return -v, true
		case n.Operator == "+":
			return v, true
		}
	case *parser.InfixExpression:
		if n == nil {
			return 0, false
		}
		l, lok := a.constIntDepth(n.Left, depth+1)
		r, rok := a.constIntDepth(n.Right, depth+1)
		if !lok || !rok {
			return 0, false
		}
		switch n.Operator {
		case "+":
			return l + r, true
		case "-":
			return l - r, true
		case "*":
			return l * r, true
		}
	case *parser.Identifier:
		if n == nil {
			return 0, false
		}
		if cs := a.constDeclaration(n.Value); cs != nil && cs.Value != nil {
			return a.constIntDepth(cs.Value, depth+1)
		}
	}
	return 0, false
}

// constDeclaration finds the CONST a name refers to. A CONST written at the
// top of a program is wanted by the TYPE declarations before the pass that
// defines it has run, so the program itself is looked through as well.
func (a *Analyzer) constDeclaration(name string) *parser.ConstStatement {
	if sym := a.resolveName(name); sym != nil {
		if sym.Kind != SymConstant {
			return nil
		}
		cs, _ := sym.Node.(*parser.ConstStatement)
		return cs
	}
	if a.program == nil {
		return nil
	}
	var found *parser.ConstStatement
	var look func(list []parser.Statement, depth int)
	look = func(list []parser.Statement, depth int) {
		for _, st := range list {
			switch s := st.(type) {
			case *parser.ConstStatement:
				if s != nil && s.Name != nil && strings.EqualFold(s.Name.Value, name) && found == nil {
					found = s
				}
			case *parser.BlockStatement:
				if s != nil && s.Inline && depth < 4 {
					look(s.Statements, depth+1)
				}
			}
		}
	}
	look(a.program.Statements, 0)
	return found
}

// recordArrayBounds checks the bounds of an array that is a field of a TYPE
// and notes its lower one. Such an array is stored inside the record, so
// its size has to be known when compiling.
func (a *Analyzer) recordArrayBounds(spec *parser.TypeSpec, t *Type) {
	t.InRecord = true
	if _, ok := a.constInt(spec.ArraySize); !ok {
		a.errorOnce(spec.Token.Line, "the size of an array inside a TYPE must be known when compiling",
			"use a number or a CONST: scores(1 TO 5) AS INTEGER")
	}
	if spec.ArrayLower == nil {
		return
	}
	lo, ok := a.constInt(spec.ArrayLower)
	if !ok {
		a.errorOnce(spec.Token.Line, "the size of an array inside a TYPE must be known when compiling",
			"use a number or a CONST: scores(1 TO 5) AS INTEGER")
		return
	}
	t.Lower, t.HasLower = lo, true
}

// lowerBound works out the lower bound written in a DIM or REDIM.
func (a *Analyzer) lowerBound(line int, name string, lower parser.Expression) (int, bool) {
	lo, ok := a.constInt(lower)
	if !ok {
		a.errorOnce(line, "the lower bound of "+name+" must be known when compiling",
			"write it as a number or a CONST: DIM "+name+"(1 TO n). The upper bound may be anything.")
	}
	return lo, ok
}

func (a *Analyzer) analyzeReDimStatement(s *parser.ReDimStatement) {
	for _, d := range s.Dims {
		if t := a.analyzeExpression(d); !t.IsNumeric() && t.Kind != TypeAny {
			a.error(s.Token.Line, "the size of %s must be a number, got %s", s.Name.Value, t.String())
		}
	}
	for _, lo := range s.Lowers {
		if lo != nil {
			a.analyzeExpression(lo)
		}
	}
	if s.Type != nil {
		a.resolveTypeSpec(s.Type)
	}
	// REDIM resizes an existing list; verify the name resolves.
	sym := a.resolveName(s.Name.Value)
	if sym == nil {
		a.error(s.Token.Line, "REDIM target %s was not declared (use DIM %s() AS T first)", s.Name.Value, s.Name.Value)
		return
	}
	s.Name.Value = sym.Name

	// REDIM a(1 TO n): the array starts at 1 from now on. Its lower bound
	// belongs to the variable, so it can be given once and not moved.
	t := sym.Type
	for i := range s.Dims {
		if t == nil || (t.Kind != TypeSlice && t.Kind != TypeArray) {
			break
		}
		if i < len(s.Lowers) && s.Lowers[i] != nil {
			lo, ok := a.lowerBound(s.Token.Line, s.Name.Value, s.Lowers[i])
			switch {
			case !ok:
			case t.HasLower && t.Lower != lo:
				a.errorWithHint(s.Token.Line, "REDIM cannot move the lower bound of %s (it is %d)",
					"an array keeps the lower bound it was first given; only its size changes", s.Name.Value, t.Lower)
			case !t.HasLower:
				if ds, isDim := sym.Node.(*parser.DimStatement); isDim && ds != nil && len(ds.Dims) > 0 {
					a.errorWithHint(s.Token.Line, "REDIM cannot move the lower bound of %s",
						"declare it with the bound it is to have -- DIM "+s.Name.Value+"(1 TO 10) -- or with none: DIM "+
							s.Name.Value+"() AS type", s.Name.Value)
				} else {
					t.Lower, t.HasLower = lo, true
				}
			}
		}
		t = t.ElementType
	}
}

func (a *Analyzer) analyzeRecordIO(s *parser.RecordIOStatement) {
	verb := "GET"
	if s.Put {
		verb = "PUT"
	}
	if t := a.analyzeExpression(s.File); !t.IsNumeric() && t.Kind != TypeAny {
		a.error(s.Token.Line, "%s needs a file number, got %s", verb, t.String())
	}
	if s.Pos != nil {
		if t := a.analyzeExpression(s.Pos); !t.IsNumeric() && t.Kind != TypeAny {
			a.error(s.Token.Line, "the position in %s must be a number, got %s", verb, t.String())
		}
	}
	if s.Var == nil {
		return
	}
	t := a.analyzeExpression(s.Var)
	if !assignable(s.Var) {
		a.errorWithHint(s.Token.Line, "%s needs a variable to move the data to or from",
			"use: "+verb+" #1, recordNumber, variable", verb)
		return
	}
	if !recordStorable(t, 0) {
		a.errorWithHint(s.Token.Line, "%s cannot store a value of type %s",
			"a record is made of numbers, strings and TYPEs built from those", verb, t.String())
	}
}

// assignable reports whether an expression names something a value can be
// put into: a variable, a field or an element.
func assignable(e parser.Expression) bool {
	switch n := e.(type) {
	case *parser.Identifier, *parser.MemberExpression, *parser.IndexExpression:
		return true
	case *parser.CallExpression:
		return n.IsIndex
	}
	return false
}

// recordStorable reports whether a value of the type has a fixed layout of
// bytes that GET and PUT can read and write.
func recordStorable(t *Type, depth int) bool {
	if t == nil || depth > 16 {
		return false
	}
	switch t.Kind {
	case TypeInteger, TypeLong, TypeSingle, TypeDouble, TypeString, TypeBoolean, TypeAny:
		return true
	case TypeSlice, TypeArray:
		return t.InRecord && recordStorable(t.ElementType, depth+1)
	case TypeStruct:
		for _, f := range t.Fields {
			if !recordStorable(f.Type, depth+1) {
				return false
			}
		}
		return true
	}
	return false
}

func (a *Analyzer) analyzeFieldStatement(s *parser.FieldStatement) {
	if t := a.analyzeExpression(s.File); !t.IsNumeric() && t.Kind != TypeAny {
		a.error(s.Token.Line, "FIELD needs a file number, got %s", t.String())
	}
	for i, v := range s.Vars {
		if t := a.analyzeExpression(s.Widths[i]); !t.IsNumeric() && t.Kind != TypeAny {
			a.error(s.Token.Line, "a FIELD width must be a number, got %s", t.String())
		}
		t := a.analyzeExpression(v)
		if !assignable(v) || (t.Kind != TypeString && t.Kind != TypeAny) {
			a.errorWithHint(s.Token.Line, "FIELD lays a record out over STRING variables",
				"use: FIELD #1, 20 AS name$, 8 AS amount$")
		}
	}
}

// analyzeMidAssignment recognises the statement form of MID$:
//
//	MID$(text$, start, count) = replacement$
//
// It reports whether stmt was one.
func (a *Analyzer) analyzeMidAssignment(stmt *parser.AssignmentStatement) bool {
	call, ok := stmt.Left.(*parser.CallExpression)
	if !ok || call == nil || stmt.Operator != "" || len(call.Arguments) < 2 || len(call.Arguments) > 3 {
		return false
	}
	ident, ok := call.Function.(*parser.Identifier)
	if !ok || ident == nil {
		return false
	}
	sym := a.resolveName(ident.Value)
	if sym == nil {
		sym = a.builtinBySuffix(ident.Value)
	}
	if sym == nil || !sym.Builtin || sym.Name != "Mid" {
		return false
	}
	ident.Value = sym.Name
	stmt.MidAssign = true

	target := a.analyzeExpression(call.Arguments[0])
	if !assignable(call.Arguments[0]) || (target.Kind != TypeString && target.Kind != TypeAny) {
		a.errorWithHint(stmt.Token.Line, "MID$(...) = needs a STRING variable to change",
			"use: MID$(text$, start, count) = replacement$")
	}
	for _, arg := range call.Arguments[1:] {
		if t := a.analyzeExpression(arg); !t.IsNumeric() && t.Kind != TypeAny {
			a.error(stmt.Token.Line, "the positions in MID$ must be numbers, got %s", t.String())
		}
	}
	if t := a.analyzeExpression(stmt.Value); t.Kind != TypeString && t.Kind != TypeAny {
		a.error(stmt.Token.Line, "MID$(...) = needs a STRING on the right, got %s", t.String())
	}
	return true
}

// subscriptType checks the subscripts of name(i, j) -- brackets after a
// list or map -- and returns the type of the element they pick.
func (a *Analyzer) subscriptType(call *parser.CallExpression, t *Type, name string) *Type {
	for _, arg := range call.Arguments {
		argType := a.analyzeExpression(arg)
		if !indexableKind(t) {
			a.error(call.Token.Line, "too many subscripts for %s", name)
			return AnyType
		}
		switch t.Kind {
		case TypeMap:
			if t.KeyType != nil && !t.KeyType.IsCompatibleWith(argType) {
				a.error(call.Token.Line, "map key type mismatch: expected %s, got %s", t.KeyType.String(), argType.String())
			}
			t = t.ElementType
		case TypeJSON:
			t = AnyType
		case TypeString, TypeBytes:
			if !argType.IsNumeric() && argType.Kind != TypeAny {
				a.error(call.Token.Line, "array index must be a number")
			}
			t = ByteType
		default:
			if !argType.IsNumeric() && argType.Kind != TypeAny {
				a.error(call.Token.Line, "array index must be a number")
			}
			t = t.ElementType
		}
		if t == nil {
			t = AnyType
		}
	}
	return t
}

// arrayFieldType returns the type of the field a member expression names,
// when the object is one of the program's own records and the field is a
// list, an array or a map. It returns nil for anything else.
func (a *Analyzer) arrayFieldType(mem *parser.MemberExpression) *Type {
	if id, ok := mem.Object.(*parser.Identifier); ok && (a.resolveName(id.Value) == nil || a.isPackageName(id.Value)) {
		return nil
	}
	t := a.analyzeExpression(mem.Object)
	if t != nil && t.Kind == TypePointer {
		t = t.ElementType
	}
	if t == nil || t.Kind != TypeStruct || mem.Member == nil {
		return nil
	}
	field, _ := a.findField(t, mem.Member.Value)
	if field == nil || field.Type == nil {
		return nil
	}
	switch field.Type.Kind {
	case TypeSlice, TypeArray, TypeMap:
		mem.Member.Value = field.Name
		return field.Type
	}
	return nil
}

// checkEvent checks the n of ON TIMER(n) and ON KEY(n) where it is written
// as a number: a timer counts whole seconds from 1 to 86400, and the keys
// that can be trapped are F1 to F10 (1 to 10), the arrows (11 up, 12 left,
// 13 right, 14 down) and F11 and F12 (30 and 31).
func (a *Analyzer) checkEvent(line int, event string, arg parser.Expression) {
	n, ok := a.constInt(arg)
	if !ok {
		return
	}
	switch {
	case event == "TIMER" && (n < 1 || n > 86400):
		a.errorWithHint(line, "ON TIMER(n) counts seconds, from 1 to 86400",
			"ON TIMER(1) GOSUB Tick runs the subroutine at Tick once a second")
	case event == "KEY" && !((n >= 1 && n <= 14) || n == 30 || n == 31):
		a.errorWithHint(line, "KEY(%d) is not a key that can be trapped",
			"1 to 10 are F1 to F10; 11, 12, 13 and 14 the up, left, right and down arrows; 30 and 31 F11 and F12", n)
	}
}
