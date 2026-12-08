package parser

import (
	"strings"

	"github.com/zditech/dbasic/pkg/lexer"
)

// This file holds the second batch of classic-BASIC statements: explicit
// array bounds, DEFINT and its relatives, COMMON, the long DEF FN, run-time
// error trapping (RESUME), record files (GET, PUT, FIELD, SEEK), and the
// statements that are a runtime function written without brackets (NAME,
// FILES, WIDTH, VIEW PRINT ...).
//
// None of their words is reserved. Each is recognised only at the start of a
// statement, only when what follows could not make the word a variable or a
// call, and never when the program has a SUB or FUNCTION of that name.

// collectUserRoutines notes the name of every SUB and FUNCTION in the
// source before parsing starts, by running a copy of the lexer over it.
func (p *Parser) collectUserRoutines() {
	p.userRoutines = map[string]bool{}
	if p.l == nil {
		return
	}
	scan := *p.l
	prev := lexer.Token{Type: lexer.TOKEN_NEWLINE}
	inInterface := false // the methods an INTERFACE lists are not routines
	for {
		tok := scan.NextToken()
		if tok.Type == lexer.TOKEN_EOF {
			return
		}
		if tok.Type == lexer.TOKEN_IDENT && strings.EqualFold(tok.Literal, "INTERFACE") {
			switch prev.Type {
			case lexer.TOKEN_NEWLINE:
				inInterface = true
			case lexer.TOKEN_END:
				inInterface = false
			}
		}
		if !inInterface && (prev.Type == lexer.TOKEN_SUB || prev.Type == lexer.TOKEN_FUNCTION) &&
			(tok.Type == lexer.TOKEN_IDENT || lexer.IsKeywordToken(tok.Type)) {
			p.userRoutines[strings.ToUpper(tok.Literal)] = true
		}
		prev = tok
	}
}

// nameOnlyKeywords are the soft keywords that never begin a statement of
// their own. At the start of a line one of them can only be a name, so a
// SUB called Explicit or Base may be called without brackets.
var nameOnlyKeywords = map[lexer.TokenType]bool{
	lexer.TOKEN_STEP: true, lexer.TOKEN_BYTES: true, lexer.TOKEN_STRING_TYPE: true,
	lexer.TOKEN_BASE: true, lexer.TOKEN_EXPLICIT: true, lexer.TOKEN_PRESERVE: true,
	lexer.TOKEN_FROM: true, lexer.TOKEN_TO: true, lexer.TOKEN_JSON: true,
	lexer.TOKEN_MAP: true, lexer.TOKEN_CHAN: true, lexer.TOKEN_POINTER: true,
	lexer.TOKEN_CHANNEL: true, lexer.TOKEN_EMBED: true, lexer.TOKEN_IMPLEMENTS: true,
	lexer.TOKEN_ANY: true, lexer.TOKEN_ERROR_TYPE: true, lexer.TOKEN_INTEGER: true,
	lexer.TOKEN_LONG: true, lexer.TOKEN_SINGLE: true, lexer.TOKEN_DOUBLE: true,
	lexer.TOKEN_BOOLEAN: true, lexer.TOKEN_BSTRING: true, lexer.TOKEN_GOFUNC: true,
	lexer.TOKEN_UNTIL: true,
}

// labelShape reports whether the current word is written as a label: the
// word, a colon, and the end of the line. `Clear:` alone on a line is a
// label called Clear; `CLS : PRINT` is two statements.
func (p *Parser) labelShape() bool {
	if !p.peekTokenIs(lexer.TOKEN_COLON) {
		return false
	}
	saved := p.snapshot()
	defer p.restore(saved)
	p.nextToken()
	return p.peekTokenIs(lexer.TOKEN_NEWLINE) || p.peekTokenIs(lexer.TOKEN_EOF) || p.peekTokenIs(lexer.TOKEN_COMMENT)
}

// wordOperator returns the precedence of EQV or IMP, the two operators
// that are plain words to the lexer, and 0 for any other token.
func wordOperator(tok lexer.Token) int {
	if tok.Type != lexer.TOKEN_IDENT || len(tok.Literal) != 3 {
		return 0
	}
	switch strings.ToUpper(tok.Literal) {
	case "EQV":
		return EQV_PREC
	case "IMP":
		return IMP_PREC
	}
	return 0
}

// peekWordOperator is wordOperator for the next token. A name can only
// follow a finished operand as one of these operators, so there is nothing
// else `a EQV b` could mean.
func (p *Parser) peekWordOperator() int {
	return wordOperator(p.peekToken)
}

// parseFileNumberArg lets a file number be written with its # where a value
// is expected, as in INPUT$(5, #1).
func (p *Parser) parseFileNumberArg() Expression {
	p.nextToken()
	return p.parseExpression(PREFIX)
}

// finishNext deals with what follows the NEXT that closed a loop: nothing,
// the loop's variable, or a list of variables closing several loops at once
// (NEXT j, i).
func (p *Parser) finishNext() {
	if !p.isIdentLike(p.peekToken.Type) {
		return
	}
	p.nextToken()
	if p.peekTokenIs(lexer.TOKEN_COMMA) {
		// The comma stands for the NEXT of the loop around this one.
		p.nextList = true
	}
}

// acceptStaticRoutine consumes the STATIC that may end a SUB or FUNCTION
// line and reports whether it was there.
func (p *Parser) acceptStaticRoutine() bool {
	if p.peekTokenIs(lexer.TOKEN_STATIC) {
		p.nextToken()
		return true
	}
	return false
}

// makeLocalsStatic applies `SUB name STATIC`: every variable the routine
// DIMs keeps its value from one call to the next. A DIM whose size or
// starting value is worked out when the routine runs cannot be set up
// beforehand and stays an ordinary local.
func makeLocalsStatic(body *BlockStatement) {
	literalOnly := func(e Expression) bool {
		ok := true
		Inspect(e, func(n Node) bool {
			switch n.(type) {
			case *IntegerLiteral, *FloatLiteral, *StringLiteral, *BooleanLiteral, *PrefixExpression, *InfixExpression:
			default:
				ok = false
			}
			return ok
		})
		return ok
	}
	Inspect(body, func(n Node) bool {
		switch s := n.(type) {
		case *FunctionLiteral:
			return false
		case *DimStatement:
			if s.Global || s.Type == nil {
				return true
			}
			for _, d := range append(append([]Expression{s.Value}, s.Dims...), s.Lowers...) {
				if d != nil && !literalOnly(d) {
					return true
				}
			}
			s.IsStatic = true
		}
		return true
	})
}

// implicitType is the type a name has without an AS: from its suffix, or
// failing that from a DEFINT / DEFSTR ... that covers its first letter. It
// returns nil when neither says.
func (p *Parser) implicitType(tok lexer.Token) *TypeSpec {
	if t := suffixType(tok); t != nil {
		return t
	}
	if tok.Literal == "" || p.defTypes == nil {
		return nil
	}
	c := tok.Literal[0]
	if c >= 'a' && c <= 'z' {
		c -= 'a' - 'A'
	}
	if name, ok := p.defTypes[c]; ok {
		return &TypeSpec{Token: tok, Name: name}
	}
	return nil
}

// parseDefType parses `DEFINT A-Z`, `DEFSTR S, T-V`. The current token is
// the DEFxxx word; typeName is the type it gives.
func (p *Parser) parseDefType(typeName string) Statement {
	tok := p.curToken
	letter := func() (byte, bool) {
		lit := p.curToken.Literal
		if len(lit) != 1 || !((lit[0] >= 'a' && lit[0] <= 'z') || (lit[0] >= 'A' && lit[0] <= 'Z')) {
			p.errorAt(p.curToken, "expected a letter after "+strings.ToUpper(tok.Literal),
				"write a letter or a range of letters: "+strings.ToUpper(tok.Literal)+" A-Z")
			return 0, false
		}
		c := lit[0]
		if c >= 'a' {
			c -= 'a' - 'A'
		}
		return c, true
	}
	if p.defTypes == nil {
		p.defTypes = map[byte]string{}
	}
	for {
		p.nextToken()
		from, ok := letter()
		if !ok {
			return nil
		}
		to := from
		if p.peekTokenIs(lexer.TOKEN_MINUS) {
			p.nextToken()
			p.nextToken()
			if to, ok = letter(); !ok {
				return nil
			}
		}
		if to < from {
			from, to = to, from
		}
		for c := from; c <= to; c++ {
			p.defTypes[c] = typeName
		}
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	snapshot := make(map[byte]string, len(p.defTypes))
	for c, name := range p.defTypes {
		snapshot[c] = name
	}
	p.defSteps = append(p.defSteps, DefTypeStep{Line: tok.Line, Types: snapshot})
	return &BlockStatement{Token: tok, Inline: true}
}

// ImplicitTypeName is the type of a variable that an OPTION IMPLICIT program
// uses without declaring it: what its suffix says (name$ is a STRING), or
// failing that what the last DEFINT / DEFSTR ... above its first use says
// for its first letter, or failing both DOUBLE -- the type DBasic gives every
// classic number that has no suffix.
func ImplicitTypeName(program *Program, tok lexer.Token) string {
	if t := suffixType(tok); t != nil {
		return t.Name
	}
	if program == nil || tok.Literal == "" {
		return "DOUBLE"
	}
	c := tok.Literal[0]
	if c >= 'a' && c <= 'z' {
		c -= 'a' - 'A'
	}
	name := "DOUBLE"
	for _, step := range program.DefTypes {
		if step.Line > tok.Line {
			break
		}
		if t, ok := step.Types[c]; ok {
			name = t
		}
	}
	return name
}

// parseBounds parses the bounds of an array up to and including the closing
// bracket: `10`, `3, 4`, `1 TO 10`, `-5 TO 5, 1 TO 3`. The current token is
// the opening bracket. lowers is nil unless some bound was written with TO.
func (p *Parser) parseBounds() (dims, lowers []Expression, ok bool) {
	explicit := false
	for {
		p.nextToken()
		bound := p.parseExpression(LOWEST)
		if bound == nil {
			return nil, nil, false
		}
		var lower Expression
		if p.peekTokenIs(lexer.TOKEN_TO) {
			p.nextToken()
			p.nextToken()
			lower = bound
			if bound = p.parseExpression(LOWEST); bound == nil {
				return nil, nil, false
			}
			explicit = true
		}
		dims = append(dims, bound)
		lowers = append(lowers, lower)
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	if !p.expectPeek(lexer.TOKEN_RPAREN) {
		return nil, nil, false
	}
	if !explicit {
		lowers = nil
	}
	return dims, lowers, true
}

// parseArrayField parses a field of a TYPE that is an array:
//
//	scores(1 TO 5) AS INTEGER
//	grid(2, 2) AS DOUBLE
//
// The current token is the field's name and the next the opening bracket.
func (p *Parser) parseArrayField(stmt *TypeStatement) bool {
	name := p.curToken
	p.nextToken()
	dims, lowers, ok := p.parseBounds()
	if !ok {
		return false
	}
	var elem *TypeSpec
	if p.peekTokenIs(lexer.TOKEN_AS) {
		p.nextToken()
		p.nextToken()
		elem = p.parseTypeSpec()
	} else {
		elem = p.implicitType(name)
		if elem == nil {
			p.peekError(lexer.TOKEN_AS)
		}
	}
	if elem == nil {
		return false
	}
	// The first bound is the outermost list.
	spec := elem
	for i := len(dims) - 1; i >= 0; i-- {
		spec = &TypeSpec{Token: name, IsArray: true, BasicArray: true, ArraySize: dims[i],
			ElementType: spec, Name: "[]" + spec.Name}
		if lowers != nil {
			spec.ArrayLower = lowers[i]
		}
	}
	stmt.Fields = append(stmt.Fields, &FieldDeclaration{
		Token: name, Name: &Identifier{Token: name, Value: name.Literal}, Type: spec,
	})
	return true
}

// parseDefBody parses the statements of a long DEF FN up to END DEF. The
// current token is the end of the DEF line.
func (p *Parser) parseDefBody(fn *FunctionStatement) *BlockStatement {
	block := &BlockStatement{Token: p.curToken, Statements: []Statement{}}
	p.skipNewlines()
	closes := func() bool { return p.curTokenIs(lexer.TOKEN_END) && p.peekIsWord("DEF") }
	for !p.curTokenIs(lexer.TOKEN_EOF) {
		if p.curTokenIs(lexer.TOKEN_INT) && p.numberedCloser(closes) {
			block.Statements = append(block.Statements, &LabelStatement{Token: p.curToken, Name: p.curToken.Literal})
			p.nextToken()
			continue
		}
		if closes() {
			p.nextToken() // DEF
			return block
		}
		if p.curTokenIs(lexer.TOKEN_END) && (p.peekTokenIs(lexer.TOKEN_SUB) || p.peekTokenIs(lexer.TOKEN_FUNCTION)) {
			break
		}
		block.Statements = appendStatement(block.Statements, p.parseStatement())
		if p.abortBlock {
			p.abortBlock = false
			continue
		}
		p.nextToken()
		p.skipNewlines()
	}
	p.errorAt(fn.Token, "DEF "+fn.Name.Value+" has no END DEF",
		"a DEF FN that does not fit on one line ends with END DEF")
	return block
}

// parseOpenStatement parses the forms of OPEN:
//
//	OPEN path FOR INPUT|OUTPUT|APPEND|RANDOM|BINARY AS #n [LEN = length]
//	OPEN path AS #n [LEN = length]            (RANDOM)
//	OPEN "I", #n, path [, length]             (the oldest form)
func (p *Parser) parseOpenStatement() Statement {
	stmt := &OpenStatement{Token: p.curToken}
	p.nextToken()
	first := p.parseExpression(LOWEST)
	if first == nil {
		return nil
	}

	if p.peekTokenIs(lexer.TOKEN_COMMA) {
		stmt.ModeExpr = first
		p.nextToken()
		if p.peekTokenIs(lexer.TOKEN_HASH) {
			p.nextToken()
		}
		p.nextToken()
		stmt.FileNum = p.parseExpression(LOWEST)
		if !p.expectPeek(lexer.TOKEN_COMMA) {
			return nil
		}
		p.nextToken()
		stmt.Path = p.parseExpression(LOWEST)
		if p.peekTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
			p.nextToken()
			stmt.RecLen = p.parseExpression(LOWEST)
		}
		if stmt.FileNum == nil || stmt.Path == nil {
			return nil
		}
		return stmt
	}

	stmt.Path = first
	stmt.Mode = "RANDOM"
	if p.peekTokenIs(lexer.TOKEN_FOR) {
		p.nextToken()
		p.nextToken()
		stmt.Mode = strings.ToUpper(p.curToken.Literal)
		switch stmt.Mode {
		case "INPUT", "OUTPUT", "APPEND", "RANDOM", "BINARY":
		default:
			p.errorAt(p.curToken, "unknown file mode: "+p.curToken.Literal,
				"use FOR INPUT, FOR OUTPUT, FOR APPEND, FOR RANDOM or FOR BINARY")
			return nil
		}
	} else if !p.peekTokenIs(lexer.TOKEN_AS) && !p.peekIsWord("ACCESS") {
		p.peekError(lexer.TOKEN_FOR)
		return nil
	}
	// ACCESS READ WRITE, SHARED, LOCK READ: who else may use the file. One
	// program has the file to itself here, so they are read and passed over.
	for p.peekIsWord("ACCESS") || p.peekIsWord("LOCK") || p.peekIsWord("READ") || p.peekIsWord("WRITE") ||
		p.peekTokenIs(lexer.TOKEN_SHARED) {
		p.nextToken()
	}
	if !p.expectPeek(lexer.TOKEN_AS) {
		return nil
	}
	if p.peekTokenIs(lexer.TOKEN_HASH) {
		p.nextToken()
	}
	p.nextToken()
	if stmt.FileNum = p.parseExpression(LOWEST); stmt.FileNum == nil {
		return nil
	}
	if p.peekIsWord("LEN") {
		p.nextToken()
		if !p.expectPeek(lexer.TOKEN_ASSIGN) {
			return nil
		}
		p.nextToken()
		if stmt.RecLen = p.parseExpression(LOWEST); stmt.RecLen == nil {
			return nil
		}
	}
	return stmt
}

// parseRecordIO parses `GET [#]n [, [position] [, variable]]` and the same
// for PUT. The current token is the word GET or PUT.
func (p *Parser) parseRecordIO(put bool) Statement {
	stmt := &RecordIOStatement{Token: p.curToken, Put: put}
	if p.peekTokenIs(lexer.TOKEN_HASH) {
		p.nextToken()
	}
	p.nextToken()
	if stmt.File = p.parseExpression(LOWEST); stmt.File == nil {
		return nil
	}
	if !p.peekTokenIs(lexer.TOKEN_COMMA) {
		return stmt
	}
	p.nextToken()
	if !p.peekTokenIs(lexer.TOKEN_COMMA) {
		if isStmtEnd(p.peekToken.Type) {
			return stmt
		}
		p.nextToken()
		if stmt.Pos = p.parseExpression(LOWEST); stmt.Pos == nil {
			return nil
		}
	}
	if p.peekTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		p.nextToken()
		if stmt.Var = p.parseExpression(LESSGREATER); stmt.Var == nil {
			return nil
		}
	}
	return stmt
}

// parseFieldStatement parses `FIELD [#]n, width AS name$, ...`.
func (p *Parser) parseFieldStatement() Statement {
	stmt := &FieldStatement{Token: p.curToken}
	if p.peekTokenIs(lexer.TOKEN_HASH) {
		p.nextToken()
	}
	p.nextToken()
	if stmt.File = p.parseExpression(LOWEST); stmt.File == nil {
		return nil
	}
	for p.peekTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		p.nextToken()
		width := p.parseExpression(LOWEST)
		if width == nil || !p.expectPeek(lexer.TOKEN_AS) {
			return nil
		}
		p.nextToken()
		target := p.parseExpression(LESSGREATER)
		if target == nil {
			return nil
		}
		stmt.Widths = append(stmt.Widths, width)
		stmt.Vars = append(stmt.Vars, target)
	}
	if len(stmt.Vars) == 0 {
		p.errorAt(stmt.Token, "FIELD needs at least one variable", "use: FIELD #1, 20 AS name$, 8 AS amount$")
		return nil
	}
	return stmt
}

// skipStatement moves to the last token of the current statement and
// returns a statement that does nothing.
func (p *Parser) skipStatement(tok lexer.Token) Statement {
	for !isStmtEnd(p.peekToken.Type) {
		p.nextToken()
	}
	return &BlockStatement{Token: tok, Inline: true}
}

// twoArgs parses `a [, b]` after a statement word, giving missing for a b
// that is not written.
func (p *Parser) twoArgs(tok lexer.Token, missing int64) (Expression, Expression, bool) {
	p.nextToken()
	a := p.parseExpression(LOWEST)
	var b Expression = intLit(tok, missing)
	if p.peekTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		p.nextToken()
		b = p.parseExpression(LOWEST)
	}
	return a, b, a != nil && b != nil
}

// parseClassicStatement2 recognises the statement words of this file. The
// arguments are what parseClassicStatement worked out about the next token.
func (p *Parser) parseClassicStatement2(end, operand, name bool) (Statement, bool) {
	tok := p.curToken
	word := strings.ToUpper(tok.Literal)
	// A SUB or FUNCTION of the program's own has the name first.
	if p.userRoutines[word] {
		return nil, false
	}
	hash := p.peekTokenIs(lexer.TOKEN_HASH)
	bare := end && !p.labelShape()

	switch word {
	case "DEFINT", "DEFLNG", "DEFSNG", "DEFDBL", "DEFSTR":
		if name && len(p.peekToken.Literal) == 1 {
			types := map[string]string{"DEFINT": "INTEGER", "DEFLNG": "LONG", "DEFSNG": "SINGLE",
				"DEFDBL": "DOUBLE", "DEFSTR": "STRING"}
			return p.parseDefType(types[word]), true
		}
	case "COMMON":
		// One program is the whole of it here, so COMMON is a DIM SHARED.
		if name || p.peekTokenIs(lexer.TOKEN_SHARED) {
			return p.parseDimList(false), true
		}
	case "RESUME":
		switch {
		case p.peekTokenIs(lexer.TOKEN_NEXT):
			p.nextToken()
			return &ResumeStatement{Token: tok, Kind: ResumeNext}, true
		case bare:
			return &ResumeStatement{Token: tok}, true
		case p.peekTokenIs(lexer.TOKEN_INT) || name:
			p.nextToken()
			if p.curTokenIs(lexer.TOKEN_INT) && p.curToken.Literal == "0" {
				return &ResumeStatement{Token: tok}, true
			}
			return &ResumeStatement{Token: tok, Kind: ResumeLabel, Label: p.curToken.Literal}, true
		}
	case "LPRINT":
		if operand || bare || p.peekTokenIs(lexer.TOKEN_SEMICOLON) || p.peekTokenIs(lexer.TOKEN_COMMA) {
			stmt := p.parsePrintStatement()
			if stmt != nil {
				stmt.Printer = true
			}
			return stmt, true
		}
	case "LSET", "RSET":
		if name {
			p.nextToken()
			target := p.parseExpression(LESSGREATER)
			if target == nil || !p.expectPeek(lexer.TOKEN_ASSIGN) {
				return nil, true
			}
			eq := p.curToken
			p.nextToken()
			value := p.parseExpression(LOWEST)
			if value == nil {
				return nil, true
			}
			fn := map[string]string{"LSET": "LSetStr", "RSET": "RSetStr"}[word]
			call := &CallExpression{Token: tok, Function: &Identifier{Token: tok, Value: fn},
				Arguments: []Expression{target, value}}
			return &AssignmentStatement{Token: eq, Left: target, Value: call}, true
		}
	case "NAME":
		if operand {
			p.nextToken()
			from := p.parseExpression(LOWEST)
			if from == nil || !p.expectPeek(lexer.TOKEN_AS) {
				return nil, true
			}
			p.nextToken()
			to := p.parseExpression(LOWEST)
			if to == nil {
				return nil, true
			}
			return callStmt(tok, "RenameFile", from, to), true
		}
	case "FILES":
		if bare {
			return callStmt(tok, "Files", &StringLiteral{Token: tok, Value: ""}), true
		}
		if operand {
			p.nextToken()
			return callStmt(tok, "Files", p.parseExpression(LOWEST)), true
		}
	case "ENVIRON":
		if operand {
			p.nextToken()
			return callStmt(tok, "SetEnvPair", p.parseExpression(LOWEST)), true
		}
	case "SHELL":
		if bare {
			return callStmt(tok, "ShellRun", &StringLiteral{Token: tok, Value: ""}), true
		}
		if operand {
			p.nextToken()
			return callStmt(tok, "ShellRun", p.parseExpression(LOWEST)), true
		}
	case "SEEK":
		if hash || operand {
			if hash {
				p.nextToken()
			}
			p.nextToken()
			n := p.parseExpression(LOWEST)
			if n == nil || !p.expectPeek(lexer.TOKEN_COMMA) {
				return nil, true
			}
			p.nextToken()
			return callStmt(tok, "SeekFile", n, p.parseExpression(LOWEST)), true
		}
	case "GET", "PUT":
		if hash || operand {
			return p.parseRecordIO(word == "PUT"), true
		}
	case "FIELD":
		if hash || operand {
			return p.parseFieldStatement(), true
		}
	case "WIDTH":
		switch {
		case hash || p.peekIsWord("LPRINT") || p.peekTokenIs(lexer.TOKEN_STRING):
			// The width of a file or of the printer: lines are not wrapped
			// here, so there is nothing to set.
			return p.skipStatement(tok), true
		case operand:
			cols, rows, ok := p.twoArgs(tok, 0)
			if !ok {
				return nil, true
			}
			return callStmt(tok, "Width", cols, rows), true
		}
	case "VIEW":
		if p.peekTokenIs(lexer.TOKEN_PRINT) {
			p.nextToken()
			if isStmtEnd(p.peekToken.Type) {
				return callStmt(tok, "ViewPrint", intLit(tok, 0), intLit(tok, 0)), true
			}
			p.nextToken()
			top := p.parseExpression(LOWEST)
			if top == nil || !p.expectPeek(lexer.TOKEN_TO) {
				return nil, true
			}
			p.nextToken()
			return callStmt(tok, "ViewPrint", top, p.parseExpression(LOWEST)), true
		}
	case "CLEAR":
		// CLEAR [, , stack]: there are no memory areas to set aside, and
		// variables keep their values.
		if bare || p.peekTokenIs(lexer.TOKEN_COMMA) {
			return p.skipStatement(tok), true
		}
	case "TRON", "TROFF":
		if bare {
			return p.skipStatement(tok), true
		}
	case "RUN":
		if bare || p.peekTokenIs(lexer.TOKEN_INT) {
			p.errorAt(tok, "RUN with no program name is not supported",
				"a compiled program cannot be started again from inside itself; RUN \"file\" starts another program")
			return p.skipStatement(tok), true
		}
	case "TIMER":
		if p.peekIsWord("ON") || p.peekIsWord("OFF") || p.peekIsWord("STOP") {
			p.nextToken()
			return &EventSwitchStatement{Token: tok, Event: "TIMER", Mode: strings.ToUpper(p.curToken.Literal)}, true
		}
	case "KEY":
		// KEY(n) ON / OFF / STOP switches a key trap. KEY ON and KEY OFF,
		// which showed and hid the function-key line at the bottom of the
		// screen, are accepted: there is no such line.
		if p.peekIsWord("ON") || p.peekIsWord("OFF") {
			saved := p.snapshot()
			p.nextToken()
			if isStmtEnd(p.peekToken.Type) {
				return &BlockStatement{Token: tok, Inline: true}, true
			}
			p.restore(saved)
		}
		if tried := (tryKey{"key", p.curToken.Line, p.curToken.Column}); p.peekTokenIs(lexer.TOKEN_LPAREN) && !p.gaveUpTries[tried] {
			saved := p.snapshot()
			p.nextToken()
			p.nextToken()
			key := p.parseExpression(LOWEST)
			if key != nil && p.peekTokenIs(lexer.TOKEN_RPAREN) {
				p.nextToken()
				if p.peekIsWord("ON") || p.peekIsWord("OFF") || p.peekIsWord("STOP") {
					p.nextToken()
					return &EventSwitchStatement{Token: tok, Event: "KEY", Key: key,
						Mode: strings.ToUpper(p.curToken.Literal)}, true
				}
			}
			p.restore(saved)
			p.triedAndFailed(tried)
		}
	}
	return nil, false
}

// parseEmbeddedStatement parses the declaration of a variable that holds
// the contents of files, put into the program when it is built:
//
//	EMBEDDED banner$ FROM "banner.txt"
//	EMBEDDED logo AS BYTES FROM "logo.png"
//	EMBEDDED site AS embed.FS FROM "static", "templates/*.html"
//
// It is Go's //go:embed. The word is EMBEDDED because EMBED already means
// something else: a type placed inside another TYPE. With no AS the
// variable is a STRING. The current token is the word EMBEDDED.
func (p *Parser) parseEmbeddedStatement() Statement {
	tok := p.curToken
	tok.Type, tok.Literal = lexer.TOKEN_DIM, "DIM"
	p.nextToken()
	stmt := &DimStatement{Token: tok, Name: &Identifier{Token: p.curToken, Value: p.curToken.Literal}}
	if p.peekTokenIs(lexer.TOKEN_AS) {
		p.nextToken()
		p.nextToken()
		if stmt.Type = p.parseTypeSpec(); stmt.Type == nil {
			return nil
		}
	} else if stmt.Type = suffixType(stmt.Name.Token); stmt.Type == nil {
		stmt.Type = &TypeSpec{Token: stmt.Name.Token, Name: "STRING"}
	}
	if !p.expectPeek(lexer.TOKEN_FROM) {
		return nil
	}
	for {
		if !p.expectPeek(lexer.TOKEN_STRING) {
			return nil
		}
		stmt.Embed = append(stmt.Embed, p.curToken.Literal)
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	return stmt
}
