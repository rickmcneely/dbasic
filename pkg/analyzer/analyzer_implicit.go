package analyzer

import (
	"strings"

	"github.com/zditech/dbasic/pkg/lexer"
	"github.com/zditech/dbasic/pkg/parser"
)

// This file is OPTION IMPLICIT: the classic rule that a name first met
// without a declaration is a new variable.
//
// It is off unless the program asks for it, because the rule turns every
// misspelt name into a fresh variable holding zero. Where it is on, the
// analyzer does what the programmer left out: at the first use of a name
// nothing declares, it writes the DIM -- of the type the name's suffix gives
// (a$ is a STRING), else what a DEFINT-family statement says for its first
// letter, else DOUBLE -- and puts it at the top of the routine the name was
// used in. From there on the variable is an ordinary one: the code generator
// never learns it was not declared.

// implicitHome is the routine whose undeclared names are being collected.
type implicitHome struct {
	scope *Scope                 // the routine's own scope
	decls []parser.Statement     // the DIMs written for it so far
	body  *parser.BlockStatement // where they go
	// module is set for a DEF FN: the names it does not declare are the
	// program's variables, not its own, as they were in every BASIC that
	// had DEF FN.
	module bool
}

// optionImplicit reads the program's OPTION statements and reports whether
// undeclared variables are allowed.
func (a *Analyzer) optionImplicit(program *parser.Program) bool {
	var implicit, explicit *parser.OptionStatement
	for _, st := range program.Statements {
		if op, ok := st.(*parser.OptionStatement); ok && op != nil {
			switch op.Kind {
			case "IMPLICIT":
				implicit = op
			case "EXPLICIT":
				explicit = op
			}
		}
	}
	if implicit != nil && explicit != nil {
		line := implicit.Token.Line
		if explicit.Token.Line > line {
			line = explicit.Token.Line
		}
		a.errorWithHint(line, "OPTION EXPLICIT and OPTION IMPLICIT cannot both be given",
			"OPTION EXPLICIT (the default) makes every variable be declared; OPTION IMPLICIT lets the first use of a name create it")
		return false
	}
	return implicit != nil
}

// declareSharedImplicits makes program-wide variables of the names that a
// SHARED statement lists and nothing declares. It runs before any routine is
// analysed, so that the main program and every routine naming the variable
// in a SHARED agree on the one variable.
func (a *Analyzer) declareSharedImplicits(program *parser.Program) {
	parser.Inspect(program, func(n parser.Node) bool {
		if ss, ok := n.(*parser.SharedStatement); ok && ss != nil {
			for _, name := range ss.Names {
				if name != nil && a.resolveName(name.Value) == nil && a.builtinBySuffix(name.Value) == nil {
					a.declareImplicit(name, 0, nil)
				}
			}
		}
		return true
	})
}

// inRoutine marks body as the routine now being analysed, whose scope is the
// current one. The function it returns ends the routine: the DIMs written
// for its undeclared variables go in at the top of the body.
func (a *Analyzer) inRoutine(body *parser.BlockStatement, module bool) func() {
	if !a.implicit || body == nil {
		return func() {}
	}
	prev := a.home
	home := &implicitHome{scope: a.symbols.CurrentScope, body: body, module: module}
	a.home = home
	return func() {
		a.home = prev
		if len(home.decls) > 0 {
			body.Statements = append(home.decls, body.Statements...)
		}
	}
}

// implicitVariable creates the variable an undeclared name stands for, in a
// program that allows it, and returns nil in one that does not. dims is the
// number of subscripts the name was used with: 0 for a plain variable.
func (a *Analyzer) implicitVariable(ident *parser.Identifier, dims int) *Symbol {
	if !a.implicit || a.home == nil || ident == nil || a.dotImport {
		return nil
	}
	name := ident.Value
	if name == "" || name == "_" || a.isPackageName(name) || a.types.Lookup(name) != nil ||
		convertibleTypeName(name) != nil {
		return nil
	}
	if a.typeParams != nil && a.typeParams[strings.ToUpper(name)] != "" {
		return nil
	}
	home := a.home
	if home.module {
		home = nil
	}
	return a.declareImplicit(ident, dims, home)
}

// declareImplicit writes the DIM for an undeclared name and defines the
// variable: in the routine given, or for the whole program when home is nil.
// An array gets the classic bounds, 0 to 10 in each direction (1 to 10 under
// OPTION BASE 1).
func (a *Analyzer) declareImplicit(ident *parser.Identifier, dims int, home *implicitHome) *Symbol {
	tok := ident.Token
	tok.Type, tok.Literal = lexer.TOKEN_IDENT, ident.Value
	dimTok := tok
	dimTok.Type, dimTok.Literal = lexer.TOKEN_DIM, "DIM"

	ds := &parser.DimStatement{
		Token: dimTok,
		Name:  &parser.Identifier{Token: tok, Value: ident.Value},
		Type:  &parser.TypeSpec{Token: tok, Name: parser.ImplicitTypeName(a.program, tok)},
	}
	for i := 0; i < dims; i++ {
		numTok := tok
		numTok.Type, numTok.Literal = lexer.TOKEN_INT, "10"
		ds.Dims = append(ds.Dims, &parser.IntegerLiteral{Token: numTok, Value: 10})
	}
	if dims > 0 {
		ds.ArraySize = ds.Dims[0]
		for _, d := range ds.Dims {
			a.analyzeExpression(d)
		}
	}
	sym := &Symbol{Name: ident.Value, Kind: SymVariable, Type: a.dimType(ds), Node: ds}

	if home == nil {
		if err := a.symbols.DefineGlobal(sym); err != nil {
			return nil
		}
		a.program.Statements = append(a.program.Statements, ds)
		return sym
	}
	if err := home.scope.Define(sym); err != nil {
		return nil
	}
	home.decls = append(home.decls, ds)
	return sym
}

// ValidEmbedPattern reports whether a string may be a file pattern of an
// EMBEDDED declaration. A pattern names files inside the project: a path
// relative to the program, with / between its parts, in which * ? and [ ]
// match as they do in a shell. It cannot be absolute or climb out with "..",
// and it is written into the generated Go only in quotes (see the code
// generator), so it must hold nothing a quoted string cannot.
func ValidEmbedPattern(pattern string) bool {
	pattern = strings.TrimPrefix(pattern, "all:")
	if pattern == "" || len(pattern) > 1024 || strings.HasPrefix(pattern, "/") {
		return false
	}
	for _, r := range pattern {
		if r < 0x20 || r == 0x7f || strings.ContainsRune("\\:\"'`<>|", r) {
			return false
		}
	}
	for _, part := range strings.Split(pattern, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// analyzeEmbedded checks an EMBEDDED declaration: where it stands, the type
// of its variable, and its patterns.
func (a *Analyzer) analyzeEmbedded(stmt *parser.DimStatement) {
	line := stmt.Token.Line
	if a.inFunctionBody || !a.symbols.IsGlobalScope() {
		a.errorWithHint(line, "EMBEDDED belongs at the top of the program, outside any SUB or FUNCTION",
			"it declares a program-wide variable that is filled in when the program is built")
	}
	single := true
	switch t := a.resolveTypeSpec(stmt.Type); {
	case t != nil && (t.Kind == TypeString || t.Kind == TypeBytes) && stmt.Type.FixedLen == nil:
	case t != nil && t.Kind == TypeSlice && t.ElementType != nil && t.ElementType.GoName == "byte":
	case stmt.Type.Name == "embed.FS" && a.symbols.GetImport("embed") != nil:
		single = false
	case stmt.Type.Name == "embed.FS":
		a.errorWithHint(line, "embed.FS needs IMPORT \"embed\"", "add the line IMPORT \"embed\" at the top of the program")
		single = false
	default:
		a.errorWithHint(line, "an EMBEDDED variable is a STRING, BYTES or an embed.FS, not %s",
			"STRING and BYTES hold one file; embed.FS (with IMPORT \"embed\") holds any number, and directories",
			stmt.Type.Name)
	}
	if single && len(stmt.Embed) != 1 {
		a.errorWithHint(line, "a STRING or BYTES variable holds exactly one embedded file",
			"for several files, or a directory, declare it AS embed.FS")
	}
	for _, pattern := range stmt.Embed {
		if !ValidEmbedPattern(pattern) {
			a.errorWithHint(line, "%q is not a file the program can embed",
				"name a file or directory inside the project, relative to the program: \"data/words.txt\" -- no drive, no leading /, no ..",
				pattern)
		}
	}
}

// analyzeCgo checks a CGO ... END CGO block. Its text is C, which is not
// looked into; but it is written into the generated Go as a comment, so it
// may hold nothing but printable text and tabs (see the code generator).
func (a *Analyzer) analyzeCgo(stmt *parser.CgoStatement) {
	if a.inFunctionBody || !a.symbols.IsGlobalScope() {
		a.errorWithHint(stmt.Token.Line, "a CGO block belongs at the top of the program, outside any SUB or FUNCTION",
			"it holds the C that the whole program sees through IMPORT \"C\"")
	}
	for i, line := range strings.Split(stmt.Text, "\n") {
		for _, r := range line {
			if (r < 0x20 && r != '\t') || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 || r == 0xFEFF {
				a.errorWithHint(stmt.Token.Line+1+i, "a CGO block may hold only printable text and tabs (found character %d)",
					"take the control character out of the C source", int(r))
				return
			}
		}
	}
}
